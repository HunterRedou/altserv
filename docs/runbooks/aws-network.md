# Runbook: AWS network (WP-07)

## Goal
Make the network for altserv in `eu-central-1` with the AWS CLI. The database
gets private subnets with no route to the internet. Only the app security
group can reach the database on port 5432.

Decision D-1: CLI runbook, no Terraform, single-AZ, app runtime ECS Express
Mode. This runbook makes no compute and no database. WP-08 makes the
database, WP-09 the app runtime.

## What this runbook makes

| Resource | Name tag | Value |
| --- | --- | --- |
| VPC | `altserv-$ENV` | `10.20.0.0/16`, DNS support and DNS hostnames on |
| Internet gateway | `altserv-$ENV` | Attached to the VPC |
| Public subnet A | `altserv-$ENV-public-a` | `10.20.0.0/24`, `eu-central-1a` |
| Public subnet B | `altserv-$ENV-public-b` | `10.20.1.0/24`, `eu-central-1b` |
| Private subnet A | `altserv-$ENV-private-a` | `10.20.10.0/24`, `eu-central-1a` |
| Private subnet B | `altserv-$ENV-private-b` | `10.20.11.0/24`, `eu-central-1b` |
| Public route table | `altserv-$ENV-public` | `0.0.0.0/0` to the internet gateway |
| Private route table | `altserv-$ENV-private` | Local route only. No internet. |
| App security group | `altserv-$ENV-app` | No ingress. Egress: 5432 to the DB group, 443 to the internet. |
| DB security group | `altserv-$ENV-db` | Ingress: 5432 from the app group only. No egress. |
| DB subnet group | `altserv-$ENV-db` | The two private subnets |

The default security group of the VPC gets all its rules removed.

### Why two availability zones with single-AZ
- RDS needs a DB subnet group with subnets in at least two availability zones.
  The instance itself runs in one zone (single-AZ, D-1).
- ECS Express Mode and an Application Load Balancer also need two zones.

### Why public subnets
The database never uses them. They hold the ECS Express Mode load balancer
and the app tasks (see "App runtime" below). Empty public subnets cost
nothing.

### Cost
VPC, subnets, route tables, internet gateway, security groups and the DB
subnet group are free. This runbook makes no NAT gateway (about 35 EUR a month
and more). WP-09 decides if the app needs one.

## App runtime: ECS Express Mode
D-1 (2026-11-30): the app runs on Amazon ECS Express Mode. App Runner does not
accept new customers since 2026-04-30.

How WP-09 uses this network:
- Give Express Mode the two public subnets and the app security group. With
  public subnets, Express Mode makes an internet-facing load balancer and
  turns on a public IP for the tasks.
- The tasks accept traffic only from the load balancer security group. WP-09
  adds that one rule to the app group.
- Outbound traffic (ECR, Secrets Manager, CloudWatch Logs, mail) goes through
  the internet gateway on port 443. No NAT gateway is necessary for this path.
- Do not give the private subnets to Express Mode. They have no route to the
  internet gateway, so Express Mode would make an internal load balancer.
- The first Express Mode service in the VPC sets the load balancer subnets
  for all later services. Always give both public subnets.

## Preconditions
- Do not use the root user. Do not write credentials in the repository or in
  `docs/work/decisions.md`.
- Make an IAM Identity Center user with MFA for the operator. Give it a
  permission set that can manage EC2 networking and RDS subnet groups, for
  example `PowerUserAccess` for the setup phase.
- Install AWS CLI v2 and log in:
  ```bash
  aws configure sso --profile altserv
  aws sso login --profile altserv
  aws sts get-caller-identity --profile altserv
  ```
  The output must show the operator user, not `root`.
- The account has no VPC with the tag `Name=altserv-$ENV` yet. If one exists,
  go to "Look up the IDs" instead.

## Set the session
Run all steps in one shell. Every step appends its IDs to a state file outside
the repository. If the shell closes, load the state file again and continue
with the next step.

```bash
export AWS_PROFILE=altserv
export AWS_REGION=eu-central-1
export ENV=pilot
export STATE="$HOME/.altserv-aws-$ENV.env"
touch "$STATE"
. "$STATE"

tags() { # tags <resource-type> <name>
  echo "ResourceType=$1,Tags=[{Key=Name,Value=$2},{Key=Project,Value=altserv},{Key=Env,Value=$ENV}]"
}
```

Check every output. Stop at the first error.

## 1. VPC and internet gateway
```bash
VPC_ID=$(aws ec2 create-vpc --cidr-block 10.20.0.0/16 \
  --tag-specifications "$(tags vpc "altserv-$ENV")" \
  --query Vpc.VpcId --output text)
echo "VPC_ID=$VPC_ID" >> "$STATE"

aws ec2 wait vpc-available --vpc-ids "$VPC_ID"
aws ec2 modify-vpc-attribute --vpc-id "$VPC_ID" --enable-dns-support '{"Value":true}'
aws ec2 modify-vpc-attribute --vpc-id "$VPC_ID" --enable-dns-hostnames '{"Value":true}'

IGW_ID=$(aws ec2 create-internet-gateway \
  --tag-specifications "$(tags internet-gateway "altserv-$ENV")" \
  --query InternetGateway.InternetGatewayId --output text)
echo "IGW_ID=$IGW_ID" >> "$STATE"
aws ec2 attach-internet-gateway --internet-gateway-id "$IGW_ID" --vpc-id "$VPC_ID"
```

## 2. Subnets
```bash
subnet() { # subnet <name> <cidr> <az>
  aws ec2 create-subnet --vpc-id "$VPC_ID" --cidr-block "$2" \
    --availability-zone "$3" \
    --tag-specifications "$(tags subnet "altserv-$ENV-$1")" \
    --query Subnet.SubnetId --output text
}

PUBLIC_A=$(subnet public-a 10.20.0.0/24 eu-central-1a)
PUBLIC_B=$(subnet public-b 10.20.1.0/24 eu-central-1b)
PRIVATE_A=$(subnet private-a 10.20.10.0/24 eu-central-1a)
PRIVATE_B=$(subnet private-b 10.20.11.0/24 eu-central-1b)
printf '%s\n' "PUBLIC_A=$PUBLIC_A" "PUBLIC_B=$PUBLIC_B" \
  "PRIVATE_A=$PRIVATE_A" "PRIVATE_B=$PRIVATE_B" >> "$STATE"
```

Do not turn on `map-public-ip-on-launch` for any subnet. ECS Express Mode sets
the public IP for its tasks itself.

## 3. Route tables
The VPC main route table stays as it is and gets no subnet. Each subnet gets
an explicit route table.

```bash
PUBLIC_RT=$(aws ec2 create-route-table --vpc-id "$VPC_ID" \
  --tag-specifications "$(tags route-table "altserv-$ENV-public")" \
  --query RouteTable.RouteTableId --output text)
PRIVATE_RT=$(aws ec2 create-route-table --vpc-id "$VPC_ID" \
  --tag-specifications "$(tags route-table "altserv-$ENV-private")" \
  --query RouteTable.RouteTableId --output text)
printf '%s\n' "PUBLIC_RT=$PUBLIC_RT" "PRIVATE_RT=$PRIVATE_RT" >> "$STATE"

aws ec2 create-route --route-table-id "$PUBLIC_RT" \
  --destination-cidr-block 0.0.0.0/0 --gateway-id "$IGW_ID"

aws ec2 associate-route-table --route-table-id "$PUBLIC_RT" --subnet-id "$PUBLIC_A"
aws ec2 associate-route-table --route-table-id "$PUBLIC_RT" --subnet-id "$PUBLIC_B"
aws ec2 associate-route-table --route-table-id "$PRIVATE_RT" --subnet-id "$PRIVATE_A"
aws ec2 associate-route-table --route-table-id "$PRIVATE_RT" --subnet-id "$PRIVATE_B"
```

Do not add a route to the private route table in this runbook.

## 4. Security groups
```bash
APP_SG=$(aws ec2 create-security-group --vpc-id "$VPC_ID" \
  --group-name "altserv-$ENV-app" --description "altserv app tasks" \
  --tag-specifications "$(tags security-group "altserv-$ENV-app")" \
  --query GroupId --output text)
DB_SG=$(aws ec2 create-security-group --vpc-id "$VPC_ID" \
  --group-name "altserv-$ENV-db" --description "altserv PostgreSQL" \
  --tag-specifications "$(tags security-group "altserv-$ENV-db")" \
  --query GroupId --output text)
printf '%s\n' "APP_SG=$APP_SG" "DB_SG=$DB_SG" >> "$STATE"

# A new group allows all egress. Remove that rule from both groups.
ALL_EGRESS='[{"IpProtocol":"-1","IpRanges":[{"CidrIp":"0.0.0.0/0"}]}]'
aws ec2 revoke-security-group-egress --group-id "$APP_SG" --ip-permissions "$ALL_EGRESS"
aws ec2 revoke-security-group-egress --group-id "$DB_SG" --ip-permissions "$ALL_EGRESS"

# Database: 5432 from the app group only.
aws ec2 authorize-security-group-ingress --group-id "$DB_SG" \
  --ip-permissions "[{\"IpProtocol\":\"tcp\",\"FromPort\":5432,\"ToPort\":5432,\"UserIdGroupPairs\":[{\"GroupId\":\"$APP_SG\",\"Description\":\"altserv app\"}]}]"

# App: 5432 to the database group, 443 for AWS APIs, ECR and mail.
aws ec2 authorize-security-group-egress --group-id "$APP_SG" \
  --ip-permissions "[{\"IpProtocol\":\"tcp\",\"FromPort\":5432,\"ToPort\":5432,\"UserIdGroupPairs\":[{\"GroupId\":\"$DB_SG\",\"Description\":\"altserv database\"}]}]"
aws ec2 authorize-security-group-egress --group-id "$APP_SG" \
  --ip-permissions '[{"IpProtocol":"tcp","FromPort":443,"ToPort":443,"IpRanges":[{"CidrIp":"0.0.0.0/0","Description":"HTTPS to AWS APIs and providers"}]}]'
```

The app group has no ingress rule yet. WP-09 adds one rule from the load
balancer security group to the app port. Do not add `0.0.0.0/0` ingress.

Remove all rules from the default security group so that nothing uses it by
accident:

```bash
DEFAULT_SG=$(aws ec2 describe-security-groups \
  --filters "Name=vpc-id,Values=$VPC_ID" "Name=group-name,Values=default" \
  --query 'SecurityGroups[0].GroupId' --output text)
echo "DEFAULT_SG=$DEFAULT_SG" >> "$STATE"
RULES=$(aws ec2 describe-security-group-rules \
  --filters "Name=group-id,Values=$DEFAULT_SG" \
  --query 'SecurityGroupRules[].[SecurityGroupRuleId,IsEgress]' --output text)
IN=$(awk '$2=="False"{print $1}' <<<"$RULES")
OUT=$(awk '$2=="True"{print $1}' <<<"$RULES")
[ -n "$IN" ] && aws ec2 revoke-security-group-ingress --group-id "$DEFAULT_SG" --security-group-rule-ids $IN
[ -n "$OUT" ] && aws ec2 revoke-security-group-egress --group-id "$DEFAULT_SG" --security-group-rule-ids $OUT
```

## 5. DB subnet group
```bash
aws rds create-db-subnet-group \
  --db-subnet-group-name "altserv-$ENV-db" \
  --db-subnet-group-description "altserv private subnets" \
  --subnet-ids "$PRIVATE_A" "$PRIVATE_B" \
  --tags Key=Name,Value="altserv-$ENV-db" Key=Project,Value=altserv Key=Env,Value="$ENV"
echo "DB_SUBNET_GROUP=altserv-$ENV-db" >> "$STATE"
```

## Verify
Run all checks. Each one must print the expected value. In a new shell, run
"Set the session" first so that the IDs come from the state file.

```bash
# 1. DNS is on. Expect: True True
aws ec2 describe-vpc-attribute --vpc-id "$VPC_ID" --attribute enableDnsSupport \
  --query EnableDnsSupport.Value --output text
aws ec2 describe-vpc-attribute --vpc-id "$VPC_ID" --attribute enableDnsHostnames \
  --query EnableDnsHostnames.Value --output text

# 2. The private route table has only the local route. Expect: local
aws ec2 describe-route-tables --route-table-ids "$PRIVATE_RT" \
  --query 'RouteTables[0].Routes[].GatewayId' --output text

# 3. Both private subnets use the private route table. Expect: two lines
aws ec2 describe-route-tables --route-table-ids "$PRIVATE_RT" \
  --query 'RouteTables[0].Associations[].SubnetId' --output text | tr '\t' '\n'

# 4. No subnet gives a public IP on launch. Expect: False four times
aws ec2 describe-subnets --filters "Name=vpc-id,Values=$VPC_ID" \
  --query 'Subnets[].MapPublicIpOnLaunch' --output text

# 5. DB ingress: one rule, tcp 5432, source = APP_SG, no CIDR.
#    Expect one line: tcp 5432 5432 <APP_SG> None
aws ec2 describe-security-group-rules \
  --filters "Name=group-id,Values=$DB_SG" \
  --query 'SecurityGroupRules[?IsEgress==`false`].[IpProtocol,FromPort,ToPort,ReferencedGroupInfo.GroupId,CidrIpv4]' \
  --output text

# 6. DB egress: none. Expect: empty output
aws ec2 describe-security-group-rules \
  --filters "Name=group-id,Values=$DB_SG" \
  --query 'SecurityGroupRules[?IsEgress==`true`].SecurityGroupRuleId' --output text

# 7. App ingress: none. Expect: empty output
aws ec2 describe-security-group-rules \
  --filters "Name=group-id,Values=$APP_SG" \
  --query 'SecurityGroupRules[?IsEgress==`false`].SecurityGroupRuleId' --output text

# 8. Default security group: no rules. Expect: empty output
aws ec2 describe-security-group-rules \
  --filters "Name=group-id,Values=$DEFAULT_SG" \
  --query 'SecurityGroupRules[].SecurityGroupRuleId' --output text

# 9. DB subnet group: two zones, both private subnets. Expect: eu-central-1a and eu-central-1b
aws rds describe-db-subnet-groups --db-subnet-group-name "altserv-$ENV-db" \
  --query 'DBSubnetGroups[0].Subnets[].[SubnetIdentifier,SubnetAvailabilityZone.Name]' \
  --output text
```

## Look up the IDs
WP-08 and WP-09 need the IDs. They are not secret, but they are specific to
the account. Keep them in the state file, not in the repository. To make the
state file again from the tags:

```bash
export AWS_PROFILE=altserv AWS_REGION=eu-central-1 ENV=pilot
STATE="$HOME/.altserv-aws-$ENV.env"
VPC_ID=$(aws ec2 describe-vpcs --filters "Name=tag:Name,Values=altserv-$ENV" \
  --query 'Vpcs[0].VpcId' --output text)
lookup() { # lookup <describe-command> <query> <name>
  aws ec2 "$1" --filters "Name=vpc-id,Values=$VPC_ID" "Name=tag:Name,Values=$3" \
    --query "$2" --output text
}
{
  echo "VPC_ID=$VPC_ID"
  echo "PUBLIC_A=$(lookup describe-subnets 'Subnets[0].SubnetId' "altserv-$ENV-public-a")"
  echo "PUBLIC_B=$(lookup describe-subnets 'Subnets[0].SubnetId' "altserv-$ENV-public-b")"
  echo "PRIVATE_A=$(lookup describe-subnets 'Subnets[0].SubnetId' "altserv-$ENV-private-a")"
  echo "PRIVATE_B=$(lookup describe-subnets 'Subnets[0].SubnetId' "altserv-$ENV-private-b")"
  echo "PUBLIC_RT=$(lookup describe-route-tables 'RouteTables[0].RouteTableId' "altserv-$ENV-public")"
  echo "PRIVATE_RT=$(lookup describe-route-tables 'RouteTables[0].RouteTableId' "altserv-$ENV-private")"
  echo "APP_SG=$(lookup describe-security-groups 'SecurityGroups[0].GroupId' "altserv-$ENV-app")"
  echo "DB_SG=$(lookup describe-security-groups 'SecurityGroups[0].GroupId' "altserv-$ENV-db")"
  echo "DEFAULT_SG=$(aws ec2 describe-security-groups \
    --filters "Name=vpc-id,Values=$VPC_ID" "Name=group-name,Values=default" \
    --query 'SecurityGroups[0].GroupId' --output text)"
  echo "IGW_ID=$(aws ec2 describe-internet-gateways \
    --filters "Name=attachment.vpc-id,Values=$VPC_ID" \
    --query 'InternetGateways[0].InternetGatewayId' --output text)"
  echo "DB_SUBNET_GROUP=altserv-$ENV-db"
} > "$STATE"
cat "$STATE"
```

No value may be `None`.

## Notes for the next work packages
- WP-08: create the instance with `--db-subnet-group-name "$DB_SUBNET_GROUP"`,
  `--vpc-security-group-ids "$DB_SG"` and `--no-publicly-accessible`.
- WP-08: the operator cannot reach the database from the internet. Run
  `roles.sql` and goose from a one-off task in the app security group, or add
  an SSM-managed jump host to the app group. Do not open 5432 to an IP
  address.
- WP-09: make the ECS Express Mode service in `PUBLIC_A` and `PUBLIC_B` with
  `APP_SG`. Add the load balancer to app ingress rule (see "App runtime").

## Teardown
Only for a test account or a failed first run. Delete the database (WP-08) and
the app runtime (WP-09) first.

```bash
. "$STATE"
aws rds delete-db-subnet-group --db-subnet-group-name "$DB_SUBNET_GROUP"
# The two groups refer to each other. Remove their rules before deleting them.
for g in "$APP_SG" "$DB_SG"; do
  for dir in ingress egress; do
    [ "$dir" = egress ] && e=true || e=false
    R=$(aws ec2 describe-security-group-rules --filters "Name=group-id,Values=$g" \
      --query "SecurityGroupRules[?IsEgress==\`$e\`].SecurityGroupRuleId" --output text)
    [ -n "$R" ] && aws ec2 revoke-security-group-$dir --group-id "$g" --security-group-rule-ids $R
  done
done
aws ec2 delete-security-group --group-id "$DB_SG"
aws ec2 delete-security-group --group-id "$APP_SG"
for a in $(aws ec2 describe-route-tables --route-table-ids "$PUBLIC_RT" "$PRIVATE_RT" \
  --query 'RouteTables[].Associations[].RouteTableAssociationId' --output text); do
  aws ec2 disassociate-route-table --association-id "$a"
done
for s in "$PUBLIC_A" "$PUBLIC_B" "$PRIVATE_A" "$PRIVATE_B"; do
  aws ec2 delete-subnet --subnet-id "$s"
done
aws ec2 delete-route-table --route-table-id "$PUBLIC_RT"
aws ec2 delete-route-table --route-table-id "$PRIVATE_RT"
aws ec2 detach-internet-gateway --internet-gateway-id "$IGW_ID" --vpc-id "$VPC_ID"
aws ec2 delete-internet-gateway --internet-gateway-id "$IGW_ID"
aws ec2 delete-vpc --vpc-id "$VPC_ID"
rm "$STATE"
```
