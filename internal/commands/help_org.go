package commands

// Long help of the organization and platform commands: rename, settings, password policy, calibration, cipher keys, fleet, routing and rate limits.
const (
	longOrgRename = `Change the display name of the organization given by --org or the profile.
The identifier stays the same, so API paths, profiles and files that name the
organization keep working. It needs --yes, because every member sees the new
name.`

	longOrgSettings = `Show and change the organization's settings: the scrape interval metrics
queries align to, the trace and span ID fields, theme colors, streaming
search, the usage stream, cross links and, on Enterprise, the SSO claim parser
function. Two settings, streaming_aggregation_enabled and
min_auto_refresh_interval, come from the server's environment and are shown
as read-only.

They are also the OrgSettings kind of export, apply and diff, which is
exported only when --kind names it and applied only with --yes.`

	longOrgSettingsSet = `Change some of the organization's settings. Only the keys given are sent; the
server keeps every other setting. A key is the API name (scrape_interval) or
the OrgSettings CRD name (scrapeInterval).

--set KEY=VALUE reads the value as the setting's type; cross_links takes a
JSON list. -f takes a JSON or YAML object of the same keys. Theme colors and
max_series_per_query cannot be unset once set. It needs --yes, because the
settings apply to everyone in the organization.`

	longPasswordPolicy = `Show and change the password policy of native users: length and character
rules, rotation, reuse prevention, lockout and session length. It is one
policy for the whole OpenObserve instance, not per organization, so these
commands always use the _meta organization whatever --org says, and only root
or an admin of _meta may manage it; anyone else gets 403.

It is an OpenObserve Enterprise feature from v1.2.0; an open source server
answers that the feature requires Enterprise.`

	longPasswordPolicySet = `Change the password policy of the whole instance. The file is a JSON or YAML
object of policy fields; fields it leaves out keep their current values, and
lockout fields merge one by one. The command needs --yes, prints a one-line
warning that the change is instance-wide, then reads the policy back and shows
it.

A policy stricter than before (longer minimum, a newly required character
class) flags every native user except root for a password reset, and the
command says how many. Keep apply_to_root false and the lockout threshold
reachable only by real attacks, or root can be locked out too.`

	longAlertCalibration = `Show and change the organization's alert calibration config: whether
calibration runs, how often (frequency_minutes, 60 to 43200) and over how much
alert history (window_minutes, 1 to 129600). The server creates the config with
its defaults on the first read.

It needs OpenObserve Enterprise v1.2.0 with O2_ALERT_CALIBRATION_ENABLED on.
It is also the AlertCalibrationConfig kind of export, apply and diff.`

	longCipherKey = `Manage the keys encryption functions use to encrypt and decrypt fields.
A key's name is its ID. Key material is read only from a file (--key-file) or
stdin (--key-stdin), never from a flag, and list and get replace every secret
field with [redacted]: the server's own mask shows part of the value.

It needs OpenObserve Enterprise; releases that have the O2_CIPHER_KEYS_ENABLED
setting serve cipher keys only when it is true, and otherwise the command says
the feature is switched off. Cipher keys are never exported.`

	longCipherKeyCreate = `Create a cipher key. With --key-file or --key-stdin the key material is stored
locally in OpenObserve: base64 key material for --mechanism simple (default,
with --algorithm aes-256-siv), or a Tink keyset for --mechanism tink_keyset.
With --definition the file holds the whole definition, mechanism and store,
for example an Akeyless store with its access ID and key; keep that file
private.

The server encrypts a test string with the key before saving it, so material
that does not suit the mechanism is refused and nothing is saved.`

	longCipherKeyUpdate = `Replace a cipher key's material or definition; the name cannot change. Data
encrypted with the old material cannot be decrypted with the new one.`

	longFleet = `Manage OpenTelemetry collector fleets: fleets of collectors, the collector
configurations they run as published versions, the enrollment tokens
collectors join a fleet with, and the organization's fleet settings.

Fleet management needs OpenObserve Enterprise v1.2.0. With O2_FLEET_ENABLED
off, reads still work and writes are refused. FleetSettings, FleetConfig and
Fleet are export kinds, exported only when --kind names them; enrollment
tokens are never exported.`

	longFleetList = `List the organization's fleets with the configuration version each runs.
The server creates the built-in fleet named default on the first list of an
organization that has none.`

	longFleetUpdate = `Change a fleet. --name renames it. --settings-file replaces all of its
overrides; a field left out inherits the organization default again.
--config-id, with --config-version or the configuration's latest version, sets
what the fleet runs, and the server starts a rollout to it.`

	longFleetConfigGet = `Show a collector configuration, or with --yaml the YAML of its latest version
(the draft when none is published). Credentials in the YAML, such as values of
keys naming a password, token, secret or API key, Datadog api.key, inline TLS
keys, and Authorization or -key headers, are shown as REDACTED_BY_O2_EXPORT unless --show-secrets is given;
${env:...} and ${file:...} references are shown as they are. Every document of multi-document YAML is
redacted. Redaction is classification-based: a custom component's credential
under a name the classifiers do not recognise is shown as it is, so review the
output before sharing it.`

	longFleetConfigCreate = `Create a collector configuration. The file becomes its draft, which the
server validates first; 'o2 fleet config publish' then makes it version 1. The
ID is lowercase letters, digits and dashes, and the description is fixed at
creation. YAML that still holds REDACTED_BY_O2_EXPORT is refused, here and by
publish, before anything is sent.`

	longFleetConfigValidate = `Check collector YAML against the organization's rules, such as restricted
components, without saving anything. Findings are printed one per line; the
command exits 1 when any is an error. A finding may quote the YAML: the
credentials the classifiers recognise are removed from it, in the forms a
server echoes them in. Create, publish and apply report only the number of
error findings. It is a POST, so it fails under --read-only.`

	longFleetTokenCreate = `Create an enrollment token. Collectors that enroll with it join --fleet. The
server shows the token only once, now: it is withheld unless --show-token
prints it or --token-file writes it to a file with mode 0600.`

	longFleetTokenRevoke = `Revoke an enrollment token. OpenObserve has no delete for tokens: a revoked
token stays listed, with its name taken, until its fleet is deleted. Revoking
also disconnects the collectors that enrolled with it.`

	longFleetSettingsSet = `Change the organization's fleet settings: target_collector_version,
restricted_components and fleet_defaults (heartbeat, offline and rollout
timing, health gate). The server replaces the whole object, so the file is
laid over the current settings and fields it leaves out keep their values;
null restores a built-in default.`

	longOncallRouting = `Show and set the organization's default on-call team, which receives every
incident no ownership rule claims. The server refuses to delete a team while
it is the default, so clear it first with 'o2 oncall routing set --clear'.

It needs OpenObserve Enterprise with on-call on. It is also the
OncallRoutingConfig kind of export, apply and diff.`

	longRateLimit = `Show and change the API rate limit rules: how many requests per second (or
--interval minute or hour) an organization, or a role in it, may send to each
API module operation; 0 means no limit. --global works on the defaults of
organizations without their own rules.

The routes live under the _meta organization, so only root or an admin of
_meta may use them. OpenObserve Enterprise stores rules whatever its
O2_RATE_LIMIT_ENABLED setting, but enforces them only when it is on, which
needs a NATS queue. Rate limit rules are never exported.`

	longRateLimitUpdate = `Set request thresholds. The file maps API module names, as 'o2 ratelimit
modules' lists them, to operations and thresholds, for example
{"Alerts": {"create": 10, "list": 50}}; operations the file leaves out keep
their rules. Every threshold must be a whole number: a null or blank one, or
a module without operations, is refused, since 0 means no limit. With --role
the rules apply to that role and may not exceed the module-level ones.`
)
