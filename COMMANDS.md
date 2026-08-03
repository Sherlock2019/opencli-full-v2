# Ready-to-run openCenter CLI commands, per environment

Generated from `/home/dzoan/opencli-benchmark/openCenter-cli/bin/opencenter` — opencenter version: 0.0.1-b1907da.
80 commands. Every line below is runnable as written, once the
fixture for that environment exists.

Create the fixture for an environment first:

```bash
opencenter cluster init tb-openstack --org testbench --type openstack --no-keygen --no-sops-keygen
opencenter cluster init tb-vmware --org testbench --type vmware --no-keygen --no-sops-keygen
opencenter cluster init tb-baremetal --org testbench --type baremetal --no-keygen --no-sops-keygen
opencenter cluster init tb-kind --org testbench --type kind --no-keygen --no-sops-keygen
```


## OpenStack (`--type openstack`)

The default provider. Configuration and generation work offline; discovery, sync and online validation need credentials.

| Command | Stage | Task | Needs | Ready-to-run |
|---|---|---|---|---|
| `cluster` | operate | cluster | — | `opencenter cluster --help` |
| `cluster active` | operate | cluster | — | `opencenter cluster active` |
| `cluster backup` | operate | cluster | — | `opencenter cluster backup --help` |
| `cluster backup create` | operate | cluster | — | `opencenter cluster backup create testbench/tb-openstack` |
| `cluster backup delete` | operate | cluster | — | `opencenter cluster backup delete BACKUP_ID` |
| `cluster backup list` | operate | cluster | — | `opencenter cluster backup list testbench/tb-openstack` |
| `cluster backup restore` | operate | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster backup restore BACKUP_ID` |
| `cluster backup schedule` | operate | cluster | — | `opencenter cluster backup schedule testbench/tb-openstack --interval 24h` |
| `cluster configure` | configure | cluster | — | `opencenter cluster configure testbench/tb-openstack` |
| `cluster deploy` | deploy | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster deploy testbench/tb-openstack` |
| `cluster describe` | operate | cluster | — | `opencenter cluster describe testbench/tb-openstack` |
| `cluster destroy` | teardown | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster destroy testbench/tb-openstack` |
| `cluster doctor` | validate | cluster | — | `opencenter cluster doctor testbench/tb-openstack` |
| `cluster drift` | operate | cluster | — | `opencenter cluster drift --help` |
| `cluster drift detect` | operate | cluster | — | `opencenter cluster drift detect testbench/tb-openstack` |
| `cluster drift reconcile` | operate | cluster | kubectl, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster drift reconcile testbench/tb-openstack` |
| `cluster drift schedule` | operate | cluster | — | `opencenter cluster drift schedule testbench/tb-openstack --interval 24h` |
| `cluster edit` | configure | cluster | — | `opencenter cluster edit testbench/tb-openstack` |
| `cluster env` | operate | cluster | — | `opencenter cluster env` |
| `cluster export` | operate | cluster | — | `opencenter cluster export testbench/tb-openstack` |
| `cluster generate` | generate | cluster | — | `opencenter cluster generate testbench/tb-openstack` |
| `cluster import` | init | cluster | — | `opencenter cluster import --help` |
| `cluster import apply` | init | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster import apply` |
| `cluster import report` | init | cluster | — | `opencenter cluster import report` |
| `cluster import scan` | init | cluster | git | `opencenter cluster import scan --repo https://github.com/your-org/your-cluster.git` |
| `cluster init` | init | cluster | — | `opencenter cluster init tb-openstack --org testbench --type openstack --no-keygen --no-sops-keygen` |
| `cluster list` | operate | cluster | — | `opencenter cluster list` |
| `cluster lock` | operate | cluster | — | `opencenter cluster lock testbench/tb-openstack --reason 'testing'` |
| `cluster migrate-layout` | configure | cluster | — | `opencenter cluster migrate-layout --org testbench --dry-run` |
| `cluster normalize` | configure | cluster | — | `opencenter cluster normalize testbench/tb-openstack` |
| `cluster pool` | configure | cluster | — | `opencenter cluster pool --help` |
| `cluster pool add` | configure | cluster | — | `opencenter cluster pool add --name workers --count 2` |
| `cluster pool list` | configure | cluster | — | `opencenter cluster pool list` |
| `cluster pool remove` | configure | cluster | — | `opencenter cluster pool remove workers` |
| `cluster pool scale` | configure | cluster | — | `opencenter cluster pool scale workers 3` |
| `cluster pool update` | configure | cluster | — | `opencenter cluster pool update workers --count 3` |
| `cluster service` | configure | cluster | — | `opencenter cluster service --help` |
| `cluster service disable` | configure | cluster | — | `opencenter cluster service disable loki` |
| `cluster service enable` | configure | cluster | — | `opencenter cluster service enable loki` |
| `cluster service options` | configure | cluster | — | `opencenter cluster service options loki` |
| `cluster service status` | configure | cluster | — | `opencenter cluster service status` |
| `cluster set` | configure | cluster | — | `opencenter cluster set testbench/tb-openstack opencenter.meta.env=dev` |
| `cluster status` | operate | cluster | — | `opencenter cluster status testbench/tb-openstack` |
| `cluster sync` | generate | cluster | cloud credentials | `opencenter cluster sync --help` |
| `cluster sync openstack` | generate | cluster | — | `opencenter cluster sync openstack testbench/tb-openstack` |
| `cluster unlock` | teardown | cluster | — | `opencenter cluster unlock testbench/tb-openstack --reason 'testing'` |
| `cluster use` | operate | cluster | — | `opencenter cluster use testbench/tb-openstack` |
| `cluster validate` | validate | cluster | — | `opencenter cluster validate testbench/tb-openstack` |
| `plugins` | operate | plugins | — | `opencenter plugins` |
| `secrets` | operate | secrets | — | `opencenter secrets --help` |
| `secrets decrypt` | operate | secrets | sops and age | `opencenter secrets decrypt` |
| `secrets delete` | operate | secrets | — | `opencenter secrets delete SECRET_NAME` |
| `secrets describe` | operate | secrets | — | `opencenter secrets describe SECRET_NAME` |
| `secrets encrypt` | operate | secrets | sops and age | `opencenter secrets encrypt` |
| `secrets get` | operate | secrets | — | `opencenter secrets get SECRET_NAME` |
| `secrets keys` | operate | secrets | — | `opencenter secrets keys --help` |
| `secrets keys backup` | operate | secrets | — | `opencenter secrets keys backup` |
| `secrets keys check` | operate | secrets | — | `opencenter secrets keys check` |
| `secrets keys generate` | generate | secrets | — | `opencenter secrets keys generate` |
| `secrets keys revoke` | operate | secrets | — | `opencenter secrets keys revoke` |
| `secrets keys rotate` | operate | secrets | sops and age | `opencenter secrets keys rotate` |
| `secrets keys validate` | validate | secrets | — | `opencenter secrets keys validate` |
| `secrets list` | operate | secrets | — | `opencenter secrets list` |
| `secrets login` | operate | secrets | cloud credentials | `opencenter secrets login` |
| `secrets set` | configure | secrets | — | `opencenter secrets set SECRET_NAME VALUE` |
| `secrets status` | operate | secrets | — | `opencenter secrets status` |
| `secrets sync` | generate | secrets | cloud credentials | `opencenter secrets sync testbench/tb-openstack` |
| `secrets validate` | validate | secrets | — | `opencenter secrets validate testbench/tb-openstack` |
| `settings` | operate | settings | — | `opencenter settings --help` |
| `settings edit` | configure | settings | — | `opencenter settings edit` |
| `settings explain` | operate | settings | — | `opencenter settings explain --help` |
| `settings explain cluster-defaults` | operate | settings | — | `opencenter settings explain cluster-defaults` |
| `settings get` | operate | settings | — | `opencenter settings get logging.level` |
| `settings ide` | operate | settings | — | `opencenter settings ide` |
| `settings path` | operate | settings | — | `opencenter settings path` |
| `settings reset` | operate | settings | — | `opencenter settings reset` |
| `settings set` | configure | settings | — | `opencenter settings set logging.level debug` |
| `settings view` | operate | settings | — | `opencenter settings view` |
| `shell-init` | operate | shell-init | — | `opencenter shell-init` |
| `version` | operate | version | — | `opencenter version` |

## VMware (`--type vmware`)

vSphere. Configuration and generation work offline; the rest needs a vCenter.

| Command | Stage | Task | Needs | Ready-to-run |
|---|---|---|---|---|
| `cluster` | operate | cluster | — | `opencenter cluster --help` |
| `cluster active` | operate | cluster | — | `opencenter cluster active` |
| `cluster backup` | operate | cluster | — | `opencenter cluster backup --help` |
| `cluster backup create` | operate | cluster | — | `opencenter cluster backup create testbench/tb-vmware` |
| `cluster backup delete` | operate | cluster | — | `opencenter cluster backup delete BACKUP_ID` |
| `cluster backup list` | operate | cluster | — | `opencenter cluster backup list testbench/tb-vmware` |
| `cluster backup restore` | operate | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster backup restore BACKUP_ID` |
| `cluster backup schedule` | operate | cluster | — | `opencenter cluster backup schedule testbench/tb-vmware --interval 24h` |
| `cluster configure` | configure | cluster | — | `opencenter cluster configure testbench/tb-vmware` |
| `cluster deploy` | deploy | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster deploy testbench/tb-vmware` |
| `cluster describe` | operate | cluster | — | `opencenter cluster describe testbench/tb-vmware` |
| `cluster destroy` | teardown | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster destroy testbench/tb-vmware` |
| `cluster doctor` | validate | cluster | — | `opencenter cluster doctor testbench/tb-vmware` |
| `cluster drift` | operate | cluster | — | `opencenter cluster drift --help` |
| `cluster drift detect` | operate | cluster | — | `opencenter cluster drift detect testbench/tb-vmware` |
| `cluster drift reconcile` | operate | cluster | kubectl, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster drift reconcile testbench/tb-vmware` |
| `cluster drift schedule` | operate | cluster | — | `opencenter cluster drift schedule testbench/tb-vmware --interval 24h` |
| `cluster edit` | configure | cluster | — | `opencenter cluster edit testbench/tb-vmware` |
| `cluster env` | operate | cluster | — | `opencenter cluster env` |
| `cluster export` | operate | cluster | — | `opencenter cluster export testbench/tb-vmware` |
| `cluster generate` | generate | cluster | — | `opencenter cluster generate testbench/tb-vmware` |
| `cluster import` | init | cluster | — | `opencenter cluster import --help` |
| `cluster import apply` | init | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster import apply` |
| `cluster import report` | init | cluster | — | `opencenter cluster import report` |
| `cluster import scan` | init | cluster | git | `opencenter cluster import scan --repo https://github.com/your-org/your-cluster.git` |
| `cluster init` | init | cluster | — | `opencenter cluster init tb-vmware --org testbench --type vmware --no-keygen --no-sops-keygen` |
| `cluster list` | operate | cluster | — | `opencenter cluster list` |
| `cluster lock` | operate | cluster | — | `opencenter cluster lock testbench/tb-vmware --reason 'testing'` |
| `cluster migrate-layout` | configure | cluster | — | `opencenter cluster migrate-layout --org testbench --dry-run` |
| `cluster normalize` | configure | cluster | — | `opencenter cluster normalize testbench/tb-vmware` |
| `cluster pool` | configure | cluster | — | `opencenter cluster pool --help` |
| `cluster pool add` | configure | cluster | — | `opencenter cluster pool add --name workers --count 2` |
| `cluster pool list` | configure | cluster | — | `opencenter cluster pool list` |
| `cluster pool remove` | configure | cluster | — | `opencenter cluster pool remove workers` |
| `cluster pool scale` | configure | cluster | — | `opencenter cluster pool scale workers 3` |
| `cluster pool update` | configure | cluster | — | `opencenter cluster pool update workers --count 3` |
| `cluster service` | configure | cluster | — | `opencenter cluster service --help` |
| `cluster service disable` | configure | cluster | — | `opencenter cluster service disable loki` |
| `cluster service enable` | configure | cluster | — | `opencenter cluster service enable loki` |
| `cluster service options` | configure | cluster | — | `opencenter cluster service options loki` |
| `cluster service status` | configure | cluster | — | `opencenter cluster service status` |
| `cluster set` | configure | cluster | — | `opencenter cluster set testbench/tb-vmware opencenter.meta.env=dev` |
| `cluster status` | operate | cluster | — | `opencenter cluster status testbench/tb-vmware` |
| `cluster unlock` | teardown | cluster | — | `opencenter cluster unlock testbench/tb-vmware --reason 'testing'` |
| `cluster use` | operate | cluster | — | `opencenter cluster use testbench/tb-vmware` |
| `cluster validate` | validate | cluster | — | `opencenter cluster validate testbench/tb-vmware` |
| `plugins` | operate | plugins | — | `opencenter plugins` |
| `secrets` | operate | secrets | — | `opencenter secrets --help` |
| `secrets decrypt` | operate | secrets | sops and age | `opencenter secrets decrypt` |
| `secrets delete` | operate | secrets | — | `opencenter secrets delete SECRET_NAME` |
| `secrets describe` | operate | secrets | — | `opencenter secrets describe SECRET_NAME` |
| `secrets encrypt` | operate | secrets | sops and age | `opencenter secrets encrypt` |
| `secrets get` | operate | secrets | — | `opencenter secrets get SECRET_NAME` |
| `secrets keys` | operate | secrets | — | `opencenter secrets keys --help` |
| `secrets keys backup` | operate | secrets | — | `opencenter secrets keys backup` |
| `secrets keys check` | operate | secrets | — | `opencenter secrets keys check` |
| `secrets keys generate` | generate | secrets | — | `opencenter secrets keys generate` |
| `secrets keys revoke` | operate | secrets | — | `opencenter secrets keys revoke` |
| `secrets keys rotate` | operate | secrets | sops and age | `opencenter secrets keys rotate` |
| `secrets keys validate` | validate | secrets | — | `opencenter secrets keys validate` |
| `secrets list` | operate | secrets | — | `opencenter secrets list` |
| `secrets login` | operate | secrets | cloud credentials | `opencenter secrets login` |
| `secrets set` | configure | secrets | — | `opencenter secrets set SECRET_NAME VALUE` |
| `secrets status` | operate | secrets | — | `opencenter secrets status` |
| `secrets sync` | generate | secrets | cloud credentials | `opencenter secrets sync testbench/tb-vmware` |
| `secrets validate` | validate | secrets | — | `opencenter secrets validate testbench/tb-vmware` |
| `settings` | operate | settings | — | `opencenter settings --help` |
| `settings edit` | configure | settings | — | `opencenter settings edit` |
| `settings explain` | operate | settings | — | `opencenter settings explain --help` |
| `settings explain cluster-defaults` | operate | settings | — | `opencenter settings explain cluster-defaults` |
| `settings get` | operate | settings | — | `opencenter settings get logging.level` |
| `settings ide` | operate | settings | — | `opencenter settings ide` |
| `settings path` | operate | settings | — | `opencenter settings path` |
| `settings reset` | operate | settings | — | `opencenter settings reset` |
| `settings set` | configure | settings | — | `opencenter settings set logging.level debug` |
| `settings view` | operate | settings | — | `opencenter settings view` |
| `shell-init` | operate | shell-init | — | `opencenter shell-init` |
| `version` | operate | version | — | `opencenter version` |

## Bare metal (`--type baremetal`)

Physical hosts from an inventory. No cloud API, so it is configuration and generation.

| Command | Stage | Task | Needs | Ready-to-run |
|---|---|---|---|---|
| `cluster` | operate | cluster | — | `opencenter cluster --help` |
| `cluster active` | operate | cluster | — | `opencenter cluster active` |
| `cluster backup` | operate | cluster | — | `opencenter cluster backup --help` |
| `cluster backup create` | operate | cluster | — | `opencenter cluster backup create testbench/tb-baremetal` |
| `cluster backup delete` | operate | cluster | — | `opencenter cluster backup delete BACKUP_ID` |
| `cluster backup list` | operate | cluster | — | `opencenter cluster backup list testbench/tb-baremetal` |
| `cluster backup restore` | operate | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster backup restore BACKUP_ID` |
| `cluster backup schedule` | operate | cluster | — | `opencenter cluster backup schedule testbench/tb-baremetal --interval 24h` |
| `cluster configure` | configure | cluster | — | `opencenter cluster configure testbench/tb-baremetal` |
| `cluster deploy` | deploy | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster deploy testbench/tb-baremetal` |
| `cluster describe` | operate | cluster | — | `opencenter cluster describe testbench/tb-baremetal` |
| `cluster destroy` | teardown | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster destroy testbench/tb-baremetal` |
| `cluster doctor` | validate | cluster | — | `opencenter cluster doctor testbench/tb-baremetal` |
| `cluster drift` | operate | cluster | — | `opencenter cluster drift --help` |
| `cluster drift detect` | operate | cluster | — | `opencenter cluster drift detect testbench/tb-baremetal` |
| `cluster drift reconcile` | operate | cluster | kubectl, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster drift reconcile testbench/tb-baremetal` |
| `cluster drift schedule` | operate | cluster | — | `opencenter cluster drift schedule testbench/tb-baremetal --interval 24h` |
| `cluster edit` | configure | cluster | — | `opencenter cluster edit testbench/tb-baremetal` |
| `cluster env` | operate | cluster | — | `opencenter cluster env` |
| `cluster export` | operate | cluster | — | `opencenter cluster export testbench/tb-baremetal` |
| `cluster generate` | generate | cluster | — | `opencenter cluster generate testbench/tb-baremetal` |
| `cluster import` | init | cluster | — | `opencenter cluster import --help` |
| `cluster import apply` | init | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster import apply` |
| `cluster import report` | init | cluster | — | `opencenter cluster import report` |
| `cluster import scan` | init | cluster | git | `opencenter cluster import scan --repo https://github.com/your-org/your-cluster.git` |
| `cluster init` | init | cluster | — | `opencenter cluster init tb-baremetal --org testbench --type baremetal --no-keygen --no-sops-keygen` |
| `cluster list` | operate | cluster | — | `opencenter cluster list` |
| `cluster lock` | operate | cluster | — | `opencenter cluster lock testbench/tb-baremetal --reason 'testing'` |
| `cluster migrate-layout` | configure | cluster | — | `opencenter cluster migrate-layout --org testbench --dry-run` |
| `cluster normalize` | configure | cluster | — | `opencenter cluster normalize testbench/tb-baremetal` |
| `cluster pool` | configure | cluster | — | `opencenter cluster pool --help` |
| `cluster pool add` | configure | cluster | — | `opencenter cluster pool add --name workers --count 2` |
| `cluster pool list` | configure | cluster | — | `opencenter cluster pool list` |
| `cluster pool remove` | configure | cluster | — | `opencenter cluster pool remove workers` |
| `cluster pool scale` | configure | cluster | — | `opencenter cluster pool scale workers 3` |
| `cluster pool update` | configure | cluster | — | `opencenter cluster pool update workers --count 3` |
| `cluster service` | configure | cluster | — | `opencenter cluster service --help` |
| `cluster service disable` | configure | cluster | — | `opencenter cluster service disable loki` |
| `cluster service enable` | configure | cluster | — | `opencenter cluster service enable loki` |
| `cluster service options` | configure | cluster | — | `opencenter cluster service options loki` |
| `cluster service status` | configure | cluster | — | `opencenter cluster service status` |
| `cluster set` | configure | cluster | — | `opencenter cluster set testbench/tb-baremetal opencenter.meta.env=dev` |
| `cluster status` | operate | cluster | — | `opencenter cluster status testbench/tb-baremetal` |
| `cluster unlock` | teardown | cluster | — | `opencenter cluster unlock testbench/tb-baremetal --reason 'testing'` |
| `cluster use` | operate | cluster | — | `opencenter cluster use testbench/tb-baremetal` |
| `cluster validate` | validate | cluster | — | `opencenter cluster validate testbench/tb-baremetal` |
| `plugins` | operate | plugins | — | `opencenter plugins` |
| `secrets` | operate | secrets | — | `opencenter secrets --help` |
| `secrets decrypt` | operate | secrets | sops and age | `opencenter secrets decrypt` |
| `secrets delete` | operate | secrets | — | `opencenter secrets delete SECRET_NAME` |
| `secrets describe` | operate | secrets | — | `opencenter secrets describe SECRET_NAME` |
| `secrets encrypt` | operate | secrets | sops and age | `opencenter secrets encrypt` |
| `secrets get` | operate | secrets | — | `opencenter secrets get SECRET_NAME` |
| `secrets keys` | operate | secrets | — | `opencenter secrets keys --help` |
| `secrets keys backup` | operate | secrets | — | `opencenter secrets keys backup` |
| `secrets keys check` | operate | secrets | — | `opencenter secrets keys check` |
| `secrets keys generate` | generate | secrets | — | `opencenter secrets keys generate` |
| `secrets keys revoke` | operate | secrets | — | `opencenter secrets keys revoke` |
| `secrets keys rotate` | operate | secrets | sops and age | `opencenter secrets keys rotate` |
| `secrets keys validate` | validate | secrets | — | `opencenter secrets keys validate` |
| `secrets list` | operate | secrets | — | `opencenter secrets list` |
| `secrets login` | operate | secrets | cloud credentials | `opencenter secrets login` |
| `secrets set` | configure | secrets | — | `opencenter secrets set SECRET_NAME VALUE` |
| `secrets status` | operate | secrets | — | `opencenter secrets status` |
| `secrets sync` | generate | secrets | cloud credentials | `opencenter secrets sync testbench/tb-baremetal` |
| `secrets validate` | validate | secrets | — | `opencenter secrets validate testbench/tb-baremetal` |
| `settings` | operate | settings | — | `opencenter settings --help` |
| `settings edit` | configure | settings | — | `opencenter settings edit` |
| `settings explain` | operate | settings | — | `opencenter settings explain --help` |
| `settings explain cluster-defaults` | operate | settings | — | `opencenter settings explain cluster-defaults` |
| `settings get` | operate | settings | — | `opencenter settings get logging.level` |
| `settings ide` | operate | settings | — | `opencenter settings ide` |
| `settings path` | operate | settings | — | `opencenter settings path` |
| `settings reset` | operate | settings | — | `opencenter settings reset` |
| `settings set` | configure | settings | — | `opencenter settings set logging.level debug` |
| `settings view` | operate | settings | — | `opencenter settings view` |
| `shell-init` | operate | shell-init | — | `opencenter shell-init` |
| `version` | operate | version | — | `opencenter version` |

## Kind (`--type kind`)

Local Kubernetes in containers. The only provider whose whole lifecycle runs here for nothing.

| Command | Stage | Task | Needs | Ready-to-run |
|---|---|---|---|---|
| `cluster` | operate | cluster | — | `opencenter cluster --help` |
| `cluster active` | operate | cluster | — | `opencenter cluster active` |
| `cluster backup` | operate | cluster | — | `opencenter cluster backup --help` |
| `cluster backup create` | operate | cluster | — | `opencenter cluster backup create testbench/tb-kind` |
| `cluster backup delete` | operate | cluster | — | `opencenter cluster backup delete BACKUP_ID` |
| `cluster backup list` | operate | cluster | — | `opencenter cluster backup list testbench/tb-kind` |
| `cluster backup restore` | operate | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster backup restore BACKUP_ID` |
| `cluster backup schedule` | operate | cluster | — | `opencenter cluster backup schedule testbench/tb-kind --interval 24h` |
| `cluster configure` | configure | cluster | — | `opencenter cluster configure testbench/tb-kind` |
| `cluster deploy` | deploy | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster deploy testbench/tb-kind` |
| `cluster describe` | operate | cluster | — | `opencenter cluster describe testbench/tb-kind` |
| `cluster destroy` | teardown | cluster | the provider, and the mutation gate, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster destroy testbench/tb-kind` |
| `cluster doctor` | validate | cluster | — | `opencenter cluster doctor testbench/tb-kind` |
| `cluster drift` | operate | cluster | — | `opencenter cluster drift --help` |
| `cluster drift detect` | operate | cluster | — | `opencenter cluster drift detect testbench/tb-kind` |
| `cluster drift reconcile` | operate | cluster | kubectl, OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster drift reconcile testbench/tb-kind` |
| `cluster drift schedule` | operate | cluster | — | `opencenter cluster drift schedule testbench/tb-kind --interval 24h` |
| `cluster edit` | configure | cluster | — | `opencenter cluster edit testbench/tb-kind` |
| `cluster env` | operate | cluster | — | `opencenter cluster env` |
| `cluster export` | operate | cluster | — | `opencenter cluster export testbench/tb-kind` |
| `cluster generate` | generate | cluster | — | `opencenter cluster generate testbench/tb-kind` |
| `cluster import` | init | cluster | — | `opencenter cluster import --help` |
| `cluster import apply` | init | cluster | OPENCLI_ALLOW_MUTATE=1 | `opencenter cluster import apply` |
| `cluster import report` | init | cluster | — | `opencenter cluster import report` |
| `cluster import scan` | init | cluster | git | `opencenter cluster import scan --repo https://github.com/your-org/your-cluster.git` |
| `cluster init` | init | cluster | — | `opencenter cluster init tb-kind --org testbench --type kind --no-keygen --no-sops-keygen` |
| `cluster list` | operate | cluster | — | `opencenter cluster list` |
| `cluster lock` | operate | cluster | — | `opencenter cluster lock testbench/tb-kind --reason 'testing'` |
| `cluster migrate-layout` | configure | cluster | — | `opencenter cluster migrate-layout --org testbench --dry-run` |
| `cluster normalize` | configure | cluster | — | `opencenter cluster normalize testbench/tb-kind` |
| `cluster pool` | configure | cluster | — | `opencenter cluster pool --help` |
| `cluster pool add` | configure | cluster | — | `opencenter cluster pool add --name workers --count 2` |
| `cluster pool list` | configure | cluster | — | `opencenter cluster pool list` |
| `cluster pool remove` | configure | cluster | — | `opencenter cluster pool remove workers` |
| `cluster pool scale` | configure | cluster | — | `opencenter cluster pool scale workers 3` |
| `cluster pool update` | configure | cluster | — | `opencenter cluster pool update workers --count 3` |
| `cluster service` | configure | cluster | — | `opencenter cluster service --help` |
| `cluster service disable` | configure | cluster | — | `opencenter cluster service disable loki` |
| `cluster service enable` | configure | cluster | — | `opencenter cluster service enable loki` |
| `cluster service options` | configure | cluster | — | `opencenter cluster service options loki` |
| `cluster service status` | configure | cluster | — | `opencenter cluster service status` |
| `cluster set` | configure | cluster | — | `opencenter cluster set testbench/tb-kind opencenter.meta.env=dev` |
| `cluster status` | operate | cluster | — | `opencenter cluster status testbench/tb-kind` |
| `cluster unlock` | teardown | cluster | — | `opencenter cluster unlock testbench/tb-kind --reason 'testing'` |
| `cluster use` | operate | cluster | — | `opencenter cluster use testbench/tb-kind` |
| `cluster validate` | validate | cluster | — | `opencenter cluster validate testbench/tb-kind` |
| `plugins` | operate | plugins | — | `opencenter plugins` |
| `secrets` | operate | secrets | — | `opencenter secrets --help` |
| `secrets decrypt` | operate | secrets | sops and age | `opencenter secrets decrypt` |
| `secrets delete` | operate | secrets | — | `opencenter secrets delete SECRET_NAME` |
| `secrets describe` | operate | secrets | — | `opencenter secrets describe SECRET_NAME` |
| `secrets encrypt` | operate | secrets | sops and age | `opencenter secrets encrypt` |
| `secrets get` | operate | secrets | — | `opencenter secrets get SECRET_NAME` |
| `secrets keys` | operate | secrets | — | `opencenter secrets keys --help` |
| `secrets keys backup` | operate | secrets | — | `opencenter secrets keys backup` |
| `secrets keys check` | operate | secrets | — | `opencenter secrets keys check` |
| `secrets keys generate` | generate | secrets | — | `opencenter secrets keys generate` |
| `secrets keys revoke` | operate | secrets | — | `opencenter secrets keys revoke` |
| `secrets keys rotate` | operate | secrets | sops and age | `opencenter secrets keys rotate` |
| `secrets keys validate` | validate | secrets | — | `opencenter secrets keys validate` |
| `secrets list` | operate | secrets | — | `opencenter secrets list` |
| `secrets login` | operate | secrets | cloud credentials | `opencenter secrets login` |
| `secrets set` | configure | secrets | — | `opencenter secrets set SECRET_NAME VALUE` |
| `secrets status` | operate | secrets | — | `opencenter secrets status` |
| `secrets sync` | generate | secrets | cloud credentials | `opencenter secrets sync testbench/tb-kind` |
| `secrets validate` | validate | secrets | — | `opencenter secrets validate testbench/tb-kind` |
| `settings` | operate | settings | — | `opencenter settings --help` |
| `settings edit` | configure | settings | — | `opencenter settings edit` |
| `settings explain` | operate | settings | — | `opencenter settings explain --help` |
| `settings explain cluster-defaults` | operate | settings | — | `opencenter settings explain cluster-defaults` |
| `settings get` | operate | settings | — | `opencenter settings get logging.level` |
| `settings ide` | operate | settings | — | `opencenter settings ide` |
| `settings path` | operate | settings | — | `opencenter settings path` |
| `settings reset` | operate | settings | — | `opencenter settings reset` |
| `settings set` | configure | settings | — | `opencenter settings set logging.level debug` |
| `settings view` | operate | settings | — | `opencenter settings view` |
| `shell-init` | operate | shell-init | — | `opencenter shell-init` |
| `version` | operate | version | — | `opencenter version` |

## Notes

- `PROVIDER` in a `cluster init` line is the `--type` for that section.
- Commands marked `OPENCLI_ALLOW_MUTATE=1` create or destroy real things;
  the bench refuses them without that variable set.
- A command whose *Needs* column is not satisfied still runs — it should
  fail with an explanation, and that failure is itself worth testing.
