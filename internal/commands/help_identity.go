package commands

// Long help of the identity and access commands: users, service accounts, roles, groups, resources and ingestion tokens.
const (
	longUser = `Manage the users of an organization: who can sign in and with which role.

Every change needs --yes; without it nothing is sent. A password is read only
from a file (--password-file) or from stdin (--password-stdin), never from a
flag, so it stays out of shell history and process lists.

--role is a built-in role the server offers ('o2 user roles' lists them). The
open source edition offers only admin; Enterprise without OpenFGA also only
admin; with OpenFGA it offers more. The CLI refuses a role the server does not
list, because OpenObserve turns an unknown role into Admin. --custom-role names
custom roles ('o2 role list') and needs OpenObserve Enterprise or Cloud.

List and get never print a token the server sends with a user.`

	longServiceAccount = `Manage service accounts: non-human accounts that call the API with a token.

Every change needs --yes; without it nothing is sent. A token is shown only
with --show-token (stdout) or --token-file (written with mode 0600; an existing
file is replaced only with --force), and --secret-yaml writes it into a
Kubernetes Secret manifest with the keys an OpenObserveConfig reads (username
and token; use credentialsSecretRef.key: token). List and get never print it.

--custom-role needs OpenObserve Enterprise or Cloud; an open source server would
turn a role update into Admin, so the CLI sends nothing there. rotate-token and
delete refuse the account the CLI itself signs in with unless --self is given.`

	longServiceAccountRotate = `Issue a new token for a service account. The old token stops working at once,
so the new one must go somewhere: pass --token-file, --show-token or
--secret-yaml; without one of them nothing is sent. The account the CLI signs
in with is refused unless --self is given, since rotating it cuts the CLI off.`

	longRole = `Manage custom roles: named sets of permissions on resources, granted to users
and groups. They need OpenObserve Enterprise or Cloud with OpenFGA on
(O2_OPENFGA_ENABLED=true); open source answers that the feature requires
Enterprise, and Enterprise without OpenFGA that it is switched off.

Names may hold only letters, digits and underscores; the server would rewrite
any other character, so the CLI refuses such names. A permission is written
OBJECT=PERMISSION, where OBJECT is a resource type such as stream (every
stream of the organization) or one object such as stream:app_logs, and
PERMISSION is AllowAll, AllowGet, AllowList, AllowPost, AllowPut or
AllowDelete. 'o2 resources list' shows the resource types.

Every change needs --yes. update reads the role first and sends only the
difference: grants and users it lacks are added, and only those it holds are
removed.`

	longGroup = `Manage user groups: members that share custom roles. They need OpenObserve
Enterprise or Cloud with OpenFGA on (O2_OPENFGA_ENABLED=true).

Names may hold only letters, digits and underscores. A group is created empty
and members and roles are added afterwards, because OpenObserve lists a group
only when it is created without users. Every change needs --yes; update reads
the group first and sends only the difference.`

	longIngestionToken = `Manage ingestion tokens: credentials collectors and SDKs send data with.

OpenObserve has no API to delete a token. 'disable' revokes it and is the
closest thing to a delete; the record and its name stay, so a name can never be
reused. Cycle a credential by creating a token with a new name.

Every change needs --yes; without it nothing is sent. List shows only the last
four characters of each token; 'get NAME --show-token' prints one on stdout,
and --token-file writes it with mode 0600.`
)
