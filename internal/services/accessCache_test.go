package services

import (
	"testing"

	"novelhub/pkg/constants"
)

func TestConditionsMatchFailsClosed(t *testing.T) {
	tests := []struct {
		name       string
		conditions map[string]any
		attrs      map[string]any
		want       bool
	}{
		{name: "global", conditions: map[string]any{}, want: true},
		{name: "matching library", conditions: map[string]any{"library_ids": []any{"lib-1"}}, attrs: map[string]any{"library_id": "lib-1"}, want: true},
		{name: "other library", conditions: map[string]any{"library_ids": []any{"lib-1"}}, attrs: map[string]any{"library_id": "lib-2"}},
		{name: "missing attribute", conditions: map[string]any{"library_ids": []any{"lib-1"}}},
		{name: "unknown key", conditions: map[string]any{"library_id": "lib-1"}, attrs: map[string]any{"library_id": "lib-1"}},
		{name: "extra key", conditions: map[string]any{"library_ids": []any{"lib-1"}, "owner": true}, attrs: map[string]any{"library_id": "lib-1"}},
		{name: "scalar", conditions: map[string]any{"library_ids": "lib-1"}, attrs: map[string]any{"library_id": "lib-1"}},
		{name: "empty list", conditions: map[string]any{"library_ids": []any{}}, attrs: map[string]any{"library_id": "lib-1"}},
		{name: "non string item", conditions: map[string]any{"library_ids": []any{1}}, attrs: map[string]any{"library_id": "1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := conditionsMatch(tt.conditions, tt.attrs); got != tt.want {
				t.Fatalf("conditionsMatch() = %v, want %v", got, tt.want)
			}
		})
	}
}

func BenchmarkPermissionCanRolesHotPath(b *testing.B) {
	grant := cachedRolePermission{
		PermissionKey: constants.PermBookRead,
		Effect:        "allow",
		HasConditions: true,
		ValidLibCond:  true,
		LibraryIDs:    []string{"lib-1", "lib-2"},
	}
	p := &permissionCache{
		roles: map[string]*cachedRole{
			"role-reader": {
				ID:          "role-reader",
				Name:        "USER",
				Permissions: []cachedRolePermission{grant},
				PermissionsByKey: map[string][]cachedRolePermission{
					constants.PermBookRead: {grant},
				},
			},
		},
		nameToID: map[string]string{
			"USER": "role-reader",
		},
	}
	roleIDs := []string{"role-reader"}
	roles := []constants.RoleType{constants.RoleTypeUser}
	attrs := map[string]any{"library_id": "lib-1"}

	b.ReportAllocs()
	
	for b.Loop() {
		if !p.CanRoles(roleIDs, roles, constants.PermBookRead, attrs) {
			b.Fatal("expected CanRoles to allow lib-1")
		}
		if p.IsAdmin(roleIDs, roles) {
			b.Fatal("unexpected admin")
		}
	}
}
