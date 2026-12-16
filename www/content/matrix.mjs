// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Single source for the feature matrix on the pricing page.
// status: 'available' (shipped), 'planned' (on the roadmap, not built).
// tiers: which plan includes it. Everything shipped today stays in Community.
// Plan split is a PROPOSAL and on hold; nothing is gated in the product.
export const matrix = [
  { id: 'dashboards', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'sql', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'semantic', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'schedules', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'spreadsheet', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'lineage', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'apps', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'security', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'gdpr', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'saml', status: 'available', tiers: ['community', 'business', 'enterprise'] },
  { id: 'workspaces', status: 'planned', tiers: ['business', 'enterprise'] },
  { id: 'kms', status: 'planned', tiers: ['enterprise'] },
  { id: 'whitelabel', status: 'planned', tiers: ['enterprise'] },
  { id: 'support', status: 'planned', tiers: ['business', 'enterprise'] },
];
