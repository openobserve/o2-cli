package commands

// Long help of the Enterprise kinds: anomaly alerts, downtimes, regex patterns, on-call and incident integrations.
const (
	longAnomaly = `Manage anomaly alerts, which learn a stream's usual pattern and alert when it
departs from it. They need OpenObserve Enterprise or Cloud with anomaly
detection on; an open source server answers that the feature requires
Enterprise, and nothing is changed.

Anomaly alerts live in alert folders; --folder takes a folder name or ID.
Names are not unique, so commands take a name or an ID.`

	longAnomalyCreate = `Create anomaly alerts. The file is raw API JSON (the body the UI sends, with
name, stream_name, detection_function, histogram_interval, schedule_interval
and detection_window_seconds), or AnomalyAlert CRD YAML with --crd.

--folder takes a folder name or ID and overrides the file's; a name that does
not exist is created. A name already used by an anomaly alert is refused.`

	longAnomalyUpdate = `Replace an anomaly alert's settings. It keeps its ID; its stream cannot change.

A raw file is sent as it is; give the whole object. A raw body without
folder_id keeps the current folder; one with folder_id moves the alert there.
With --crd the file is an AnomalyAlert CRD; a folderName or folderId moves the
alert, and the detection schedule restarts only when scheduleInterval changes.`

	longDowntime = `Manage downtimes, windows during which alerts, anomaly alerts, synthetic
checks or SLOs are muted. They need OpenObserve Enterprise or Cloud with
downtimes on; an open source server answers that the feature requires
Enterprise, and nothing is changed.

A broad target mutes alerts across the whole organization: a target with no
folders and no IDs covers every folder of its module. Name the folders or
items to cover, and check the targets before creating one.

Downtimes live in downtimes folders; --folder takes a folder name or ID.
Ended and cancelled downtimes stay listed until the server's retention removes
them.`

	longDowntimeCreate = `Create downtimes. The file is raw API JSON (name, targets, schedule with
starts_at and ends_at in microseconds), or Downtime CRD YAML with --crd, whose
targets may name folders by folderNames and alerts by alertRefs to Alert
documents of the same file.

A target with no folders and no IDs covers every folder of its module, which
mutes alerts across the organization. --folder takes a downtimes folder name
or ID and overrides the file's; a name that does not exist is created.`

	longDowntimeUpdate = `Replace a downtime's definition. It keeps its ID. Once a downtime has started
the server lets only its end change.

A raw file is sent with the stored version and folder unless it gives a
version. With --crd a folderName or folderId that differs moves the downtime.`

	longRegexPattern = `Manage regex patterns and the stream fields they apply to. Patterns redact,
hash, drop or detect matching text at ingestion, at search, or both. They need
OpenObserve Enterprise or Cloud; an open source server answers that the
feature requires Enterprise, and nothing is changed.

'associations' lists the patterns a stream's fields use; 'associate' and
'dissociate' change one field's pattern. A pattern still applied to a field
cannot be deleted.`

	longOncall = `Manage on-call teams: their members, schedule of rotations, escalation policy
and channel, and the ownership rules that route issues to a team by
dimensions such as service. They need OpenObserve Enterprise or Cloud with
on-call on; an open source server answers that the feature requires
Enterprise, and nothing is changed.

Teams are given by name or ID. Members are users of the organization, by
email. Routing rules are not managed here.`

	longOncallTeamCreate = `Create an on-call team. --member adds users of the organization by email and
defaults to none; newer servers refuse a team created without members, so give
at least one there. The server gives every new team a default escalation
policy.

With -f and --crd the team is created from an OncallTeam CRD with its members,
schedule, escalation policy and channel; emailFrom reads an email from a
Secret document of the same file.`

	longOncallPartSet = `Replace one part of a team with a raw API JSON body, the form 'get -o json'
prints.

schedule: {"timezone": "UTC", "rotations": [...]}; each rotation has id, name
and shift_rules with members, shift_micros and anchor_micros.
policy: {"rungs": [...], "destinations": [...], "l0": {...}}; l0 left out takes
the server's defaults.
channel: {"destinations": [...]}; an empty list means the team has no channel,
and leaving destinations out puts the team back on its policy's.`

	longIncidentIntegration = `Manage incident integrations: endpoints that Grafana, Alertmanager and other
sources post alerts to, which open or join incidents. They need OpenObserve
Enterprise or Cloud with incidents on (O2_INCIDENTS_ENABLED); an open source
server answers that the feature requires Enterprise, and nothing is changed.

An integration's token is a credential: it is never printed unless
--show-token is given, and --token-file writes it with mode 0600. The server
has no read by ID, so list and get read the list, which creates the
organization's built-in "default" integration when it has none; senders reads
one integration without that side effect.`

	longIncidentCreate = `Create an incident integration. The ID and the path senders post to are
printed, with the token left out of the path. The token itself is withheld
unless --show-token prints it on stdout or --token-file writes it with mode
0600; an existing file is replaced only with --force. A withheld token can be
replaced later with 'o2 incident-integration rotate'.`
)
