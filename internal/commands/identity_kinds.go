package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

var _ = registerCRDKind(crdKind{kind: "IngestionToken", name: "ingestion-token", plural: "ingestion-tokens", order: 120, orgWide: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.ingestionTokens("") }, plan: (*planner).planIngestionToken})

var _ = registerCRDKind(crdKind{kind: "OpenObserveServiceAccount", name: "service-account", plural: "service-accounts", order: 130, orgWide: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.serviceAccounts("") }, plan: (*planner).planServiceAccount})

var _ = registerCRDKind(crdKind{kind: "OpenObserveRole", name: "role", plural: "roles", order: 140, orgWide: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.roles("") }, plan: (*planner).planRole})

var _ = registerCRDKind(crdKind{kind: "OpenObserveGroup", name: "group", plural: "groups", order: 145, orgWide: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.groups("") }, plan: (*planner).planGroup})

// runIdentityGetCRD prints one identity object as its CRD, for 'o2 <kind> get NAME -o crd'
func runIdentityGetCRD(kind, ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	e, err := newExporter(ctx, exportOptions{configRef: crdConfigRef, namespace: crdNamespace})
	if err != nil {
		return err
	}
	var objs []exportedObject
	switch kind {
	case "ingestion-token":
		objs, err = e.ingestionTokens(ref)
	case "service-account":
		objs, err = e.serviceAccounts(ref)
	case "role":
		objs, err = e.roles(ref)
	default:
		objs, err = e.groups(ref)
	}
	if err != nil {
		return enterpriseFail(err, fmt.Sprintf("export %s '%s'", kind, ref))
	}
	if len(objs) == 0 {
		return fail(errors.New("not found"), fmt.Sprintf("%s '%s' not found", kind, ref))
	}
	return writeExport(objs[:1], exportOptions{namespace: crdNamespace})
}

// ingestionTokens exports the organization's tokens but the server's default one, never with a value
func (e *exporter) ingestionTokens(only string) ([]exportedObject, error) {
	list, err := e.client.ListIngestionTokens(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, t := range list {
		if (only != "" && t.Name != only) || (only == "" && (t.IsDefault || !e.keep(t.Name))) {
			continue
		}
		spec, notes := openobserve.IngestionTokenSpecFromServer(t)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("ingestion-token"), name: t.Name, spec: spec, notes: notes})
	}
	return out, nil
}

// serviceAccounts exports the organization's own service accounts, never with a token; custom roles only where the server has them
func (e *exporter) serviceAccounts(only string) ([]exportedObject, error) {
	list, err := e.client.ListServiceAccounts(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	roles := true
	var out []exportedObject
	for _, a := range list {
		if (only != "" && !strings.EqualFold(a.Email, only)) || (only == "" && (a.IsSystem || !e.keep(a.Email))) {
			continue
		}
		var custom []string
		if roles {
			custom, err = e.client.ServiceAccountCustomRoles(e.ctx, e.org, a.Email)
			switch {
			case openobserve.IsEnterpriseRequired(err) || openobserve.IsFeatureDisabled(err):
				roles, custom = false, nil
			case err != nil:
				return nil, err
			}
		}
		spec, notes := openobserve.ServiceAccountSpecFromServer(a, custom)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("service-account"), name: spec.Email, spec: spec, notes: notes})
	}
	return out, nil
}

// roles exports the organization's custom roles with their grants and users
func (e *exporter) roles(only string) ([]exportedObject, error) {
	names, err := e.client.ListFGARoles(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("roles", err)
	}
	var out []exportedObject
	for _, name := range names {
		if (only != "" && name != only) || !e.keep(name) {
			continue
		}
		perms, err := e.client.FGARolePermissions(e.ctx, e.org, name)
		if err != nil {
			return nil, err
		}
		users, err := e.client.FGARoleUsers(e.ctx, e.org, name)
		if err != nil {
			return nil, err
		}
		spec := openobserve.RoleSpecFromServer(name, e.org, perms, users)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("role"), name: name, spec: spec})
	}
	return out, nil
}

// groups exports the organization's groups with their members and roles
func (e *exporter) groups(only string) ([]exportedObject, error) {
	names, err := e.client.ListFGAGroups(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("groups", err)
	}
	var out []exportedObject
	for _, name := range names {
		if (only != "" && name != only) || !e.keep(name) {
			continue
		}
		g, err := e.client.GetFGAGroup(e.ctx, e.org, name)
		if err != nil {
			return nil, err
		}
		if g == nil {
			continue
		}
		spec := openobserve.GroupSpecFromServer(*g)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("group"), name: name, spec: spec})
	}
	return out, nil
}

func (p *planner) planIngestionToken(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveIngestionToken
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if !ingestionTokenNamePattern.MatchString(spec.Name) {
		return nil, fmt.Errorf("ingestion token name '%s' may hold only letters, digits, _ and -", spec.Name)
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	enabled := spec.Enabled == nil || *spec.Enabled
	plan := &objectPlan{label: "ingestion-token/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		if _, err := p.client.CreateIngestionToken(ctx, org, spec.Name, spec.Description); err != nil {
			return err
		}
		output.PrintInfo(fmt.Sprintf("ingestion token '%s' value withheld; o2 ingestion-token get %s --token-file reads it", spec.Name, spec.Name))
		if !enabled {
			return p.client.SetIngestionTokenEnabled(ctx, org, spec.Name, false)
		}
		return nil
	}}
	current, err := p.client.GetIngestionToken(p.ctx, org, spec.Name)
	if err != nil || current == nil {
		return plan, err
	}
	plan.exists = true
	stored, _ := openobserve.IngestionTokenSpecFromServer(*current)
	want := o2types.OpenObserveIngestionTokenSpec{Name: spec.Name, Description: spec.Description, Enabled: &enabled}
	plan.diffs, err = compareSpecs(want, stored, compareRules{keepUnset: map[string]bool{"description": true}})
	if err != nil {
		return nil, err
	}
	for _, d := range plan.diffs {
		if d.path[0] == "description" {
			return nil, fmt.Errorf("ingestion token '%s': spec.description cannot change after the create", spec.Name)
		}
	}
	plan.update = func(ctx context.Context) error {
		return p.client.SetIngestionTokenEnabled(ctx, org, spec.Name, enabled)
	}
	return plan, nil
}

func (p *planner) planServiceAccount(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveServiceAccount
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if !strings.Contains(spec.Email, "@") {
		return nil, fmt.Errorf("service account email '%s' is not an email address", spec.Email)
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	email := strings.ToLower(spec.Email)
	self := p.prof != nil && strings.EqualFold(p.prof.Username, email)
	refuseSelf := func() error {
		if self {
			return fmt.Errorf("'%s' is the account the CLI signs in with; apply refuses to change it", email)
		}
		return nil
	}
	plan := &objectPlan{label: "service-account/" + email, prefix: "spec", create: func(ctx context.Context) error {
		if err := refuseSelf(); err != nil {
			return err
		}
		if _, err := p.client.CreateServiceAccount(ctx, org, email, spec.FirstName, spec.LastName); err != nil {
			return err
		}
		output.PrintInfo(fmt.Sprintf("service account '%s' token withheld; o2 service-account rotate-token --token-file issues one you can keep", email))
		if len(spec.CustomRoles) > 0 {
			return p.client.SetServiceAccountCustomRoles(ctx, org, email, spec.CustomRoles)
		}
		return nil
	}}
	current, err := p.client.GetServiceAccount(p.ctx, org, email)
	if err != nil || current == nil {
		return plan, err
	}
	plan.exists = true
	var stored []string
	if len(spec.CustomRoles) > 0 {
		if stored, err = p.client.ServiceAccountCustomRoles(p.ctx, org, email); err != nil {
			return nil, err
		}
	}
	have, _ := openobserve.ServiceAccountSpecFromServer(*current, stored)
	want := o2types.OpenObserveServiceAccountSpec{Email: email, FirstName: spec.FirstName, LastName: spec.LastName, CustomRoles: sortedCopy(spec.CustomRoles)}
	if plan.diffs, err = compareSpecs(want, have, compareRules{}); err != nil {
		return nil, err
	}
	names := current.FirstName != spec.FirstName || current.LastName != spec.LastName
	plan.update = func(ctx context.Context) error {
		if err := refuseSelf(); err != nil {
			return err
		}
		if names {
			if err := p.client.UpdateServiceAccount(ctx, org, email, spec.FirstName, spec.LastName); err != nil {
				return err
			}
		}
		if len(spec.CustomRoles) > 0 && strings.Join(want.CustomRoles, ",") != strings.Join(have.CustomRoles, ",") {
			return p.client.SetServiceAccountCustomRoles(ctx, org, email, spec.CustomRoles)
		}
		return nil
	}
	return plan, nil
}

func (p *planner) planRole(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveRole
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := checkFGAName("role", spec.Name); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	desired := make([]openobserve.FGAPermission, 0, len(spec.Permissions))
	for _, perm := range spec.Permissions {
		if !oneOf(perm.Permission, fgaPermissions...) {
			return nil, fmt.Errorf("role '%s': permission '%s' is not one of %s", spec.Name, perm.Permission, strings.Join(fgaPermissions, ", "))
		}
		desired = append(desired, openobserve.FGAPermission{Object: openobserve.FGAPermissionObject(perm.Object, org), Permission: perm.Permission})
	}
	plan := &objectPlan{label: "role/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		if err := p.client.CreateFGARole(ctx, org, spec.Name); err != nil {
			return err
		}
		u := openobserve.FGARoleUpdate{Add: desired}
		if spec.Users != nil {
			u.AddUsers, _ = openobserve.DiffFGAEmails(nil, *spec.Users)
		}
		if u.Empty() {
			return nil
		}
		return p.client.UpdateFGARole(ctx, org, spec.Name, u)
	}}
	exists, err := p.client.FGARoleExists(p.ctx, org, spec.Name)
	if err != nil || !exists {
		return plan, err
	}
	plan.exists = true
	current, err := p.client.FGARolePermissions(p.ctx, org, spec.Name)
	if err != nil {
		return nil, err
	}
	var u openobserve.FGARoleUpdate
	u.Add, u.Remove = openobserve.DiffFGAPermissions(current, desired)
	var users []string
	if spec.Users != nil {
		if users, err = p.client.FGARoleUsers(p.ctx, org, spec.Name); err != nil {
			return nil, err
		}
		u.AddUsers, u.RemoveUsers = openobserve.DiffFGAEmails(users, *spec.Users)
	}
	have := openobserve.RoleSpecFromServer(spec.Name, org, current, users)
	want := openobserve.RoleSpecFromServer(spec.Name, org, desired, nil)
	want.Users, have.Users = lowerSorted(spec.Users), lowerSorted(have.Users)
	if spec.Users == nil {
		have.Users = nil
	}
	if plan.diffs, err = compareSpecs(want, have, compareRules{}); err != nil {
		return nil, err
	}
	plan.update = func(ctx context.Context) error { return p.client.UpdateFGARole(ctx, org, spec.Name, u) }
	return plan, nil
}

func (p *planner) planGroup(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveGroup
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := checkFGAName("group", spec.Name); err != nil {
		return nil, err
	}
	roles, err := p.groupRoles(spec)
	if err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "group/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		if err := p.client.CreateFGAGroup(ctx, org, spec.Name); err != nil {
			return err
		}
		u := openobserve.FGAGroupUpdate{AddRoles: roles}
		if spec.Users != nil {
			u.AddUsers, _ = openobserve.DiffFGAEmails(nil, *spec.Users)
		}
		if u.Empty() {
			return nil
		}
		return p.client.UpdateFGAGroup(ctx, org, spec.Name, u)
	}}
	current, err := p.client.GetFGAGroup(p.ctx, org, spec.Name)
	if err != nil || current == nil {
		return plan, err
	}
	plan.exists = true
	var u openobserve.FGAGroupUpdate
	u.AddRoles, u.RemoveRoles = openobserve.DiffFGANames(current.Roles, roles)
	if spec.Users != nil {
		u.AddUsers, u.RemoveUsers = openobserve.DiffFGAEmails(current.Users, *spec.Users)
	}
	have := openobserve.GroupSpecFromServer(*current)
	want := o2types.OpenObserveGroupSpec{Name: spec.Name, Roles: roles, Users: lowerSorted(spec.Users)}
	if spec.Users == nil {
		have.Users = nil
	}
	if plan.diffs, err = compareSpecs(want, have, compareRules{}); err != nil {
		return nil, err
	}
	plan.update = func(ctx context.Context) error { return p.client.UpdateFGAGroup(ctx, org, spec.Name, u) }
	return plan, nil
}

// groupRoles is spec.roles plus the role names spec.roleRefs give through OpenObserveRole documents of the same files
func (p *planner) groupRoles(spec o2types.OpenObserveGroupSpec) ([]string, error) {
	roles := append([]string{}, spec.Roles...)
	for _, ref := range spec.RoleRefs {
		var role o2types.OpenObserveRole
		found, err := p.refs.namedDoc("role", ref, &role)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("group '%s': roleRefs names '%s', which is not an OpenObserveRole in the files", spec.Name, ref)
		}
		roles = append(roles, role.Spec.Name)
	}
	out := addedMissing(nil, roles)
	sort.Strings(out)
	return out, nil
}

// lowerSorted is a member list in the lowercase form OpenObserve keeps, sorted; nil stays nil
func lowerSorted(in *[]string) *[]string {
	if in == nil {
		return nil
	}
	out := lowerAll(*in)
	sort.Strings(out)
	return &out
}

// sortedCopy is a sorted copy of in; nil and empty stay nil
func sortedCopy(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
