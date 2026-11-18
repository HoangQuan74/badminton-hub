-- name: GetAuthorizationSource :one
SELECT u.status, u.is_admin, COALESCE(r.name, '')::text AS role_name,
  COALESCE((
    SELECT jsonb_agg(jsonb_build_object(
      'organization_id', m.organization_id::text, 'organization_status', o.status,
      'role', m.role, 'status', m.status, 'venue_id', COALESCE(v.id::text, ''),
      'venue_status', COALESCE(v.status, ''), 'assignment_status', COALESCE(a.status, '')
    ) ORDER BY m.organization_id, v.id)
    FROM identity.organization_members m
    JOIN identity.organizations o ON o.id = m.organization_id
    LEFT JOIN identity.venues v ON v.organization_id = m.organization_id
    LEFT JOIN identity.venue_staff a ON a.venue_id = v.id AND a.user_id = m.user_id
    WHERE m.user_id = u.id
  ), '[]'::jsonb)::text AS memberships,
  COALESCE((
    SELECT jsonb_agg(jsonb_build_object('module', p.module, 'path', p.path, 'action', p.action) ORDER BY p.id)
    FROM identity.role_permissions rp JOIN identity.permissions p ON p.id = rp.permission_id
    WHERE rp.role_id = u.role_id
  ), '[]'::jsonb)::text AS permissions
FROM identity.users u LEFT JOIN identity.roles r ON r.id = u.role_id
WHERE u.id = $1;
