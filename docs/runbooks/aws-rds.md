# Runbook: AWS RDS for PostgreSQL (WP-08)

## Goal
Make the altserv database in `eu-central-1` with the AWS CLI. The settings
that cannot change later are correct from the start: encryption with a
customer KMS key, no public access, TLS only, deletion protection.

Decision D-1: CLI runbook, no Terraform, single-AZ. This runbook uses the
network from `aws-network.md` (WP-07). It makes no app runtime (WP-09).

## What this runbook makes

| Resource | Name | Value |
| --- | --- | --- |
| KMS key | `alias/altserv-$ENV-rds` | Customer managed, symmetric, yearly rotation on |
| Parameter group | `altserv-$ENV-pg18` | Family `postgres18`, `rds.force_ssl=1` |
| DB instance | `altserv-$ENV` | PostgreSQL 18, `db.t4g.micro`, 20 GB gp3 (auto-grow to 100 GB), single-AZ in `eu-central-1a` |
| Master secret | RDS managed | Secrets Manager, encrypted with the KMS key |
| Migrator secret | `altserv/$ENV/db-migrator` | Password of `altserv_migrator` |
| Runtime secret | `altserv/$ENV/db-runtime` | Password of `altserv_runtime`. WP-09 gives it to the app. |
| Admin host | `altserv-$ENV-db-admin` | Temporary. `t4g.nano`, SSM only, no ingress. Delete it after step 7. |

### Settings and their source

| Setting | Value | Source | Change later |
| --- | --- | --- | --- |
| Engine | PostgreSQL 18 | Tests run on PostgreSQL 18 | Major upgrade only |
| Storage encryption | KMS customer key | Card WP-08 | No. Needs a snapshot copy and a restore. |
| Public access | Off, private subnets only | WP-07 | Do not change |
| `rds.force_ssl` | `1` | Card WP-08, WP-01 | Yes, but do not |
| Deletion protection | On | Card WP-08 | Yes |
| Final snapshot | On delete | Card WP-08 | Set in the delete command, see "Teardown" |
| Backup retention (PITR) | 14 days | `docs/compliance/backup-policy.md` (14 to 35 days) | Yes |
| Multi-AZ | Off | D-1 question 4 | Yes, with a short failover |
| Master password | RDS managed secret | Card WP-08 | No plain password at any time |
| CA | `rds-ca-rsa2048-g1` | `sslmode=verify-full` | Yes |

D-2 accepts 5 minutes of data loss. RDS PITR gives about 5 minutes. WP-10
measures the restore time.

### Cost (about, eu-central-1, single-AZ)
- `db.t4g.micro`: about 15 EUR a month. Change the class later with
  `modify-db-instance` if the pilot needs more.
- 20 GB gp3: about 3 EUR a month. Backup storage up to the database size is
  free.
- KMS key: 1 USD a month. Each secret: 0.40 USD a month.
- Admin host `t4g.nano`: a few cents for each hour. Delete it after use.

## Preconditions
- WP-07 is done. The state file `$HOME/.altserv-aws-$ENV.env` has `VPC_ID`,
  `PUBLIC_A`, `APP_SG`, `DB_SG` and `DB_SUBNET_GROUP`. If it is missing, make
  it again with "Look up the IDs" in `aws-network.md`.
- The operator uses the IAM Identity Center user from WP-07, not root. The
  permission set must manage RDS, KMS, Secrets Manager, IAM roles, EC2 and
  SSM sessions.
- Installed on the operator machine: AWS CLI v2, the Session Manager plugin,
  `psql` 16 or newer, `goose`, `jq`, `curl`, `openssl`, Go, and this
  repository.
- Do not write a password, an ARN with the account ID or an endpoint into the
  repository.

## Set the session
```bash
export AWS_PROFILE=altserv
export AWS_REGION=eu-central-1
export ENV=pilot
export STATE="$HOME/.altserv-aws-$ENV.env"
. "$STATE"
aws sts get-caller-identity --query Arn --output text   # must not end in :root

TAGS="Key=Project,Value=altserv Key=Env,Value=$ENV"
```

Check every output. Stop at the first error.

## 1. KMS key
One customer key encrypts the storage, the automated backups, the snapshots
and the secrets.

```bash
KMS_KEY_ARN=$(aws kms create-key \
  --description "altserv $ENV RDS storage, backups and DB secrets" \
  --key-usage ENCRYPT_DECRYPT --key-spec SYMMETRIC_DEFAULT \
  --tags TagKey=Name,TagValue="altserv-$ENV-rds" TagKey=Project,TagValue=altserv TagKey=Env,TagValue="$ENV" \
  --query KeyMetadata.Arn --output text)
echo "KMS_KEY_ARN=$KMS_KEY_ARN" >> "$STATE"

aws kms create-alias --alias-name "alias/altserv-$ENV-rds" --target-key-id "$KMS_KEY_ARN"
aws kms enable-key-rotation --key-id "$KMS_KEY_ARN"
```

Never disable this key or schedule its deletion while a database, a snapshot
or a backup uses it. Without the key, all backups are lost.

## 2. Parameter group
```bash
DB_PARAMS="altserv-$ENV-pg18"
aws rds create-db-parameter-group \
  --db-parameter-group-name "$DB_PARAMS" \
  --db-parameter-group-family postgres18 \
  --description "altserv $ENV PostgreSQL 18" \
  --tags Key=Name,Value="$DB_PARAMS" $TAGS
echo "DB_PARAMS=$DB_PARAMS" >> "$STATE"

aws rds modify-db-parameter-group --db-parameter-group-name "$DB_PARAMS" \
  --parameters "ParameterName=rds.force_ssl,ParameterValue=1,ApplyMethod=pending-reboot"
```

PostgreSQL 18 on RDS has `rds.force_ssl=1` as the default. The explicit value
keeps it on if the default changes.

## 3. DB instance
Get the newest PostgreSQL 18 version:

```bash
PG_VERSION=$(aws rds describe-db-engine-versions --engine postgres \
  --db-parameter-group-family postgres18 --default-only \
  --query 'DBEngineVersions[0].EngineVersion' --output text)
echo "$PG_VERSION"   # expect 18.x
```

Make the instance:

```bash
DB_INSTANCE="altserv-$ENV"
aws rds create-db-instance \
  --db-instance-identifier "$DB_INSTANCE" \
  --engine postgres --engine-version "$PG_VERSION" \
  --db-instance-class db.t4g.micro \
  --storage-type gp3 --allocated-storage 20 --max-allocated-storage 100 \
  --storage-encrypted --kms-key-id "$KMS_KEY_ARN" \
  --db-name altserv \
  --master-username altserv_master \
  --manage-master-user-password --master-user-secret-kms-key-id "$KMS_KEY_ARN" \
  --db-subnet-group-name "$DB_SUBNET_GROUP" \
  --vpc-security-group-ids "$DB_SG" \
  --no-publicly-accessible \
  --no-multi-az --availability-zone eu-central-1a \
  --db-parameter-group-name "$DB_PARAMS" \
  --ca-certificate-identifier rds-ca-rsa2048-g1 \
  --backup-retention-period 14 \
  --preferred-backup-window 01:00-01:30 \
  --preferred-maintenance-window sun:02:00-sun:02:30 \
  --auto-minor-version-upgrade \
  --copy-tags-to-snapshot \
  --deletion-protection \
  --tags Key=Name,Value="$DB_INSTANCE" $TAGS \
  --query DBInstance.DBInstanceStatus --output text
echo "DB_INSTANCE=$DB_INSTANCE" >> "$STATE"

aws rds wait db-instance-available --db-instance-identifier "$DB_INSTANCE"
```

The wait takes 10 to 20 minutes. Then save the endpoint and the secret ARN:

```bash
DB_ENDPOINT=$(aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].Endpoint.Address' --output text)
MASTER_SECRET_ARN=$(aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].MasterUserSecret.SecretArn' --output text)
printf '%s\n' "DB_ENDPOINT=$DB_ENDPOINT" "MASTER_SECRET_ARN=$MASTER_SECRET_ARN" >> "$STATE"
```

The backup windows are UTC. Times are outside German working hours.

## 4. Secrets for the login roles
The app and goose never use the master user. Make one secret for each login
role from `deployments/sql/roles.sql`:

```bash
role_secret() { # role_secret <name> <role>
  aws secretsmanager create-secret --name "altserv/$ENV/$1" \
    --description "altserv $ENV PostgreSQL role $2" \
    --kms-key-id "$KMS_KEY_ARN" \
    --secret-string "$(jq -cn --arg u "$2" --arg p "$(openssl rand -hex 32)" '{username:$u,password:$p}')" \
    --tags $TAGS \
    --query ARN --output text
}
MIGRATOR_SECRET_ARN=$(role_secret db-migrator altserv_migrator)
RUNTIME_SECRET_ARN=$(role_secret db-runtime altserv_runtime)
printf '%s\n' "MIGRATOR_SECRET_ARN=$MIGRATOR_SECRET_ARN" "RUNTIME_SECRET_ARN=$RUNTIME_SECRET_ARN" >> "$STATE"
```

The passwords are hex, so they are safe in a URL.

## 5. Temporary admin host
The database has no public access. The operator reaches it through a small
EC2 host in the app security group, with an SSM port forward. The host has no
ingress rule and no SSH key.

```bash
ADMIN_ROLE="altserv-$ENV-db-admin"
aws iam create-role --role-name "$ADMIN_ROLE" \
  --assume-role-policy-document '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"ec2.amazonaws.com"},"Action":"sts:AssumeRole"}]}' \
  --tags $TAGS --query Role.Arn --output text
aws iam attach-role-policy --role-name "$ADMIN_ROLE" \
  --policy-arn arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore
aws iam create-instance-profile --instance-profile-name "$ADMIN_ROLE" \
  --query InstanceProfile.Arn --output text
aws iam add-role-to-instance-profile --instance-profile-name "$ADMIN_ROLE" --role-name "$ADMIN_ROLE"
aws iam wait instance-profile-exists --instance-profile-name "$ADMIN_ROLE"
sleep 15   # IAM needs a few seconds before EC2 accepts the profile

ADMIN_HOST=$(aws ec2 run-instances \
  --image-id resolve:ssm:/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-arm64 \
  --instance-type t4g.nano \
  --subnet-id "$PUBLIC_A" --security-group-ids "$APP_SG" --associate-public-ip-address \
  --iam-instance-profile Name="$ADMIN_ROLE" \
  --metadata-options HttpTokens=required,HttpEndpoint=enabled \
  --tag-specifications "ResourceType=instance,Tags=[{Key=Name,Value=altserv-$ENV-db-admin},{Key=Project,Value=altserv},{Key=Env,Value=$ENV}]" \
  --query 'Instances[0].InstanceId' --output text)
printf '%s\n' "ADMIN_ROLE=$ADMIN_ROLE" "ADMIN_HOST=$ADMIN_HOST" >> "$STATE"
aws ec2 wait instance-status-ok --instance-ids "$ADMIN_HOST"
```

The public IP lets the SSM agent reach AWS over port 443 (the app security
group allows only 443 and 5432 out). Nothing can connect to the host.

## 6. Open the tunnel
`sslmode=verify-full` checks that the certificate name is the RDS endpoint.
Point the endpoint name to the local tunnel for the time of the work:

```bash
curl -fsS -o "$HOME/.altserv-rds-ca-eu-central-1.pem" \
  https://truststore.pki.rds.amazonaws.com/eu-central-1/eu-central-1-bundle.pem
echo "127.0.0.1 $DB_ENDPOINT" | sudo tee -a /etc/hosts
```

Terminal 2 (keep it open):

```bash
export AWS_PROFILE=altserv AWS_REGION=eu-central-1 ENV=pilot
. "$HOME/.altserv-aws-$ENV.env"
aws ssm start-session --target "$ADMIN_HOST" \
  --document-name AWS-StartPortForwardingSessionToRemoteHost \
  --parameters "{\"host\":[\"$DB_ENDPOINT\"],\"portNumber\":[\"5432\"],\"localPortNumber\":[\"15432\"]}"
```

Local port 15432 avoids a clash with a local PostgreSQL.

## 7. Roles, migrations and the role test
Back in terminal 1. Run the commands from the repository root. Passwords stay
in environment variables and never go into a URL or the shell history.

```bash
RDS_CA="$HOME/.altserv-rds-ca-eu-central-1.pem"
DSN="host=$DB_ENDPOINT port=15432 dbname=altserv sslmode=verify-full sslrootcert=$RDS_CA"
secret() { aws secretsmanager get-secret-value --secret-id "$1" --query SecretString --output text | jq -r .password; }
MASTER_PASSWORD=$(secret "$MASTER_SECRET_ARN")
MIGRATOR_PASSWORD=$(secret "$MIGRATOR_SECRET_ARN")
RUNTIME_PASSWORD=$(secret "$RUNTIME_SECRET_ARN")
```

7.1. The master user runs `deployments/sql/roles.sql`:

```bash
PGPASSWORD="$MASTER_PASSWORD" psql "$DSN user=altserv_master" \
  -v migrator_password="$MIGRATOR_PASSWORD" \
  -v runtime_password="$RUNTIME_PASSWORD" \
  -f deployments/sql/roles.sql
```

The last line must be `COMMIT`.

7.2. `altserv_migrator` runs goose:

```bash
PGPASSWORD="$MIGRATOR_PASSWORD" goose -dir internal/db/sql/schema postgres "$DSN user=altserv_migrator" up
PGPASSWORD="$MIGRATOR_PASSWORD" goose -dir internal/db/sql/schema postgres "$DSN user=altserv_migrator" version
```

Expect `goose: version 29` (all migrations in `internal/db/sql/schema`).

7.3. `TestRuntimeRoleCannotEscalate` and `TestRuntimeRolePublicPaths`
against RDS. The tests seed rows as the connected user and then switch to
`altserv_runtime`. The RDS master user
has `BYPASSRLS`, but no rights on the tables and cannot switch to the runtime
role. Give it both for the test only, and take them back after the test:

```bash
PGPASSWORD="$MASTER_PASSWORD" psql "$DSN user=altserv_master" \
  -c "GRANT altserv_runtime TO CURRENT_USER WITH SET TRUE" \
  -c "GRANT altserv_migrator TO CURRENT_USER WITH INHERIT TRUE"

PGPASSWORD="$MASTER_PASSWORD" TEST_DB_URL="$DSN user=altserv_master" \
  go test ./internal/db . -run 'TestRuntimeRoleCannotEscalate|TestRuntimeRolePublicPaths' -count=1 -v

PGPASSWORD="$MASTER_PASSWORD" psql "$DSN user=altserv_master" \
  -c "REVOKE altserv_runtime FROM CURRENT_USER" \
  -c "REVOKE altserv_migrator FROM CURRENT_USER"
```

All subtests must `PASS`. Do not skip the `REVOKE`. The tests roll back
their rows. Run only these tests against RDS: the other DB tests write data.

7.4. Close the session:

```bash
unset MASTER_PASSWORD MIGRATOR_PASSWORD RUNTIME_PASSWORD
```

## Verify
Run all checks. Each one must print the expected value.

```bash
# 1. Instance settings.
#    Expect: True <KMS_KEY_ARN> False True 14 False 18.x
aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].[StorageEncrypted,KmsKeyId,PubliclyAccessible,DeletionProtection,BackupRetentionPeriod,MultiAZ,EngineVersion]' \
  --output text
echo "$KMS_KEY_ARN"

# 2. Network. Expect: <DB_SUBNET_GROUP> <DB_SG> active
aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].[DBSubnetGroup.DBSubnetGroupName,VpcSecurityGroups[0].VpcSecurityGroupId,VpcSecurityGroups[0].Status]' \
  --output text

# 3. Parameter group is applied. Expect: altserv-pilot-pg18 in-sync
aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].DBParameterGroups[0].[DBParameterGroupName,ParameterApplyStatus]' \
  --output text

# 4. TLS is forced. Expect: 1
aws rds describe-db-parameters --db-parameter-group-name "$DB_PARAMS" \
  --query "Parameters[?ParameterName=='rds.force_ssl'].ParameterValue" --output text

# 5. Master password in Secrets Manager, encrypted with the customer key.
#    Expect: active <KMS_KEY_ARN>
aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].MasterUserSecret.[SecretStatus,KmsKeyId]' --output text

# 6. Customer key with rotation. Expect: CUSTOMER Enabled True
aws kms describe-key --key-id "$KMS_KEY_ARN" \
  --query 'KeyMetadata.[KeyManager,KeyState]' --output text
aws kms get-key-rotation-status --key-id "$KMS_KEY_ARN" \
  --query KeyRotationEnabled --output text

# 7. PITR runs. Expect: a time in the last 10 minutes (after the first backup)
aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" \
  --query 'DBInstances[0].LatestRestorableTime' --output text

# 8. A connection without TLS fails (tunnel from step 6 open).
#    Expect: "no pg_hba.conf entry ... no encryption"
psql "host=$DB_ENDPOINT port=15432 dbname=altserv user=altserv_runtime sslmode=disable" -c 'select 1'

# 9. The runtime role connects with verify-full. Expect: altserv_runtime on
PGPASSWORD="$(aws secretsmanager get-secret-value --secret-id "$RUNTIME_SECRET_ARN" --query SecretString --output text | jq -r .password)" \
  psql "$DSN user=altserv_runtime" -tAc "select current_user, ssl from pg_stat_ssl where pid = pg_backend_pid()"
```

Also check the output of step 7: `goose: version 29` and only `PASS` lines in 7.3.

## Clean up after step 7
Delete the admin host and its role. Make it again with step 5 when a new
migration needs it, until WP-09 runs goose from a one-off task.

```bash
aws ec2 terminate-instances --instance-ids "$ADMIN_HOST" --query 'TerminatingInstances[0].CurrentState.Name' --output text
aws ec2 wait instance-terminated --instance-ids "$ADMIN_HOST"
aws iam remove-role-from-instance-profile --instance-profile-name "$ADMIN_ROLE" --role-name "$ADMIN_ROLE"
aws iam delete-instance-profile --instance-profile-name "$ADMIN_ROLE"
aws iam detach-role-policy --role-name "$ADMIN_ROLE" \
  --policy-arn arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore
aws iam delete-role --role-name "$ADMIN_ROLE"
sed -i '/^ADMIN_HOST=/d;/^ADMIN_ROLE=/d' "$STATE"
sudo sed -i "/ $DB_ENDPOINT\$/d" /etc/hosts
```

Stop the port forward in terminal 2 with Ctrl+C.

## Look up the IDs
To add the database values to the state file again:

```bash
DB_INSTANCE="altserv-$ENV"
DB_PARAMS="altserv-$ENV-pg18"
{
  echo "DB_INSTANCE=$DB_INSTANCE"
  echo "DB_PARAMS=$DB_PARAMS"
  echo "KMS_KEY_ARN=$(aws kms describe-key --key-id "alias/altserv-$ENV-rds" --query KeyMetadata.Arn --output text)"
  echo "DB_ENDPOINT=$(aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" --query 'DBInstances[0].Endpoint.Address' --output text)"
  echo "MASTER_SECRET_ARN=$(aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" --query 'DBInstances[0].MasterUserSecret.SecretArn' --output text)"
  echo "MIGRATOR_SECRET_ARN=$(aws secretsmanager describe-secret --secret-id "altserv/$ENV/db-migrator" --query ARN --output text)"
  echo "RUNTIME_SECRET_ARN=$(aws secretsmanager describe-secret --secret-id "altserv/$ENV/db-runtime" --query ARN --output text)"
} >> "$STATE"
```

No value may be `None`.

## Notes for the next work packages
- WP-09: the app gets `DB_URL` for `altserv_runtime` from
  `altserv/$ENV/db-runtime` with `sslmode=verify-full` and the RDS CA bundle
  in the image. Never give the app the master or the migrator secret.
- WP-09: run goose from a one-off task in the app security group with the
  migrator secret. Then this runbook needs no admin host.
- WP-04 is done: the public paths and the jobs work as `altserv_runtime`
  (migration 029). Run `deployments/sql/roles.sql` again before goose: it
  creates `altserv_public`, which migration 029 needs.
- WP-10: restore with `restore-db-instance-to-point-in-time`. Use the same
  KMS key, subnet group, security group and parameter group.
- WP-11: alarm on the automated backups and on `LatestRestorableTime`.

## Teardown
Only for a test account or a failed first run. Stop the app (WP-09) first.
Always make a final snapshot. Do not use `--skip-final-snapshot`.

```bash
. "$STATE"
aws rds modify-db-instance --db-instance-identifier "$DB_INSTANCE" \
  --no-deletion-protection --apply-immediately --query DBInstance.DBInstanceStatus --output text
aws rds delete-db-instance --db-instance-identifier "$DB_INSTANCE" \
  --final-db-snapshot-identifier "$DB_INSTANCE-final-$(date -u +%Y%m%d%H%M)" \
  --no-delete-automated-backups --query DBInstance.DBInstanceStatus --output text
aws rds wait db-instance-deleted --db-instance-identifier "$DB_INSTANCE"
aws rds delete-db-parameter-group --db-parameter-group-name "$DB_PARAMS"
aws secretsmanager delete-secret --secret-id "$MIGRATOR_SECRET_ARN" --recovery-window-in-days 7
aws secretsmanager delete-secret --secret-id "$RUNTIME_SECRET_ARN" --recovery-window-in-days 7
sed -i '/^DB_INSTANCE=/d;/^DB_PARAMS=/d;/^DB_ENDPOINT=/d;/^MASTER_SECRET_ARN=/d;/^MIGRATOR_SECRET_ARN=/d;/^RUNTIME_SECRET_ARN=/d' "$STATE"
```

Keep the KMS key while the final snapshot or a retained backup exists. In a
test account without snapshots, delete it with a waiting period:

```bash
aws kms delete-alias --alias-name "alias/altserv-$ENV-rds"
aws kms schedule-key-deletion --key-id "$KMS_KEY_ARN" --pending-window-in-days 30
```
