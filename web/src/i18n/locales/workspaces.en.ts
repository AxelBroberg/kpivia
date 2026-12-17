// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Workspace administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

export const workspacesEn = {
  title: 'Workspaces',
  description:
    'Divide this instance into workspaces. People only see the users and content of their own workspace.',
  tileBody: 'Separate teams or customers on one instance.',
  disabledTitle: 'Workspace isolation is off',
  disabledBody:
    'Set KPIVIA_WORKSPACES_ENABLED=true and restart to confine people to their workspace. Until then everything lives in the default workspace and workspaces cannot be created.',
  enabledNote:
    'Isolation is on. Administrators with the workspaces permission see every workspace; everyone else sees only their own.',
  listTitle: 'Workspaces',
  name: 'Name',
  slug: 'Slug',
  slugHint: 'Lowercase letters, digits and hyphens.',
  users: 'Users',
  created: 'Created',
  actions: 'Actions',
  defaultBadge: 'Default',
  create: 'Create workspace',
  creating: 'Creating…',
  created_toast: 'Workspace created.',
  delete: 'Delete',
  deleteLabel: 'Delete workspace {{name}}',
  deleted: 'Workspace deleted.',
  deleteHint: 'Only empty workspaces can be deleted.',
  moveTitle: 'Move a person',
  moveHint:
    'Their groups and content stay where they are. From their next request they see only the target workspace.',
  user: 'Person',
  target: 'Workspace',
  choose: 'Choose…',
  move: 'Move',
  moving: 'Moving…',
  moved: 'Person moved.',
} as const
