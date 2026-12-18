// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// License administration strings: a lazily registered section (see ../sections.ts), not part of the entry chunk.

export const licenseAdminEn = {
  title: 'License',
  description:
    'The edition, expiry and seats of this installation, and where to upload a license key. The key is verified on this server; nothing is sent anywhere.',
  tileBody: 'See your edition, expiry and seats, and upload a license key.',
  edition: 'Edition',
  editionBody: 'What this installation is licensed for.',
  plan: 'Edition',
  plans: {
    community: 'Community',
    business: 'Business',
    enterprise: 'Enterprise',
  },
  statusLabel: 'Status',
  statuses: {
    community: 'Community, no license key',
    active: 'Active',
    grace: 'Expired, in grace period',
    expired: 'Expired',
    not_yet_valid: 'Not valid yet',
    invalid: 'Key not valid',
  },
  company: 'Licensed to',
  licenseId: 'License id',
  expires: 'Expires',
  graceEnds: 'Paid features stop',
  instanceId: 'Instance id',
  instanceIdHint: 'Quote this id when you ask for a license that is bound to this installation.',
  copy: 'Copy instance id',
  copied: 'Instance id copied',
  source: 'Key set by',
  sources: {
    none: 'No key',
    environment: 'The server environment',
    uploaded: 'Uploaded here',
  },
  none: 'None',
  graceNotice:
    'This license has expired. Paid features stop working on {{date}}; renew the key before then. Your data and all Community features are not affected.',
  expiredNotice:
    'This license has expired and its grace period has ended. Paid features are off. Your data and all Community features are not affected.',
  notYetValidNotice:
    'This license is not valid yet. Check the server date, or ask whoever issued the key.',
  invalidNotice:
    'The license key on this server could not be verified ({{reason}}). The installation runs as Community.',
  reasons: {
    malformed: 'it is not a license key',
    unknown_key: 'it was signed with a key this version does not trust',
    bad_signature: 'the signature does not match',
    invalid_claims: 'its contents are not valid',
    other_instance: 'it was issued for another installation',
  },
  seatsTitle: 'Seats',
  seatsBody:
    'People who were active in the last {{days}} days. Going over the seats is allowed for 14 days; after that only new people cannot be activated. Nobody who already has access is ever locked out.',
  named: 'Full users',
  viewers: 'Viewers',
  usage: '{{used}} of {{limit}}',
  usageUnlimited: '{{used}}, no limit',
  overNotice:
    'You are over the seats of your license. Until {{date}} nothing changes; after that no new people can be activated.',
  blockingNotice:
    'You are over the seats and the courtesy period has ended, so no new people can be activated. Existing users are not affected.',
  atLimitNotice: 'All seats of your license are used.',
  noSeats: 'There is no license key, so no seats are metered.',
  reportTitle: 'Usage report',
  reportBody:
    'A signed report of the seat counts for usage-based billing. It holds no names or email addresses. Send it to the vendor only if you choose to; Kpivia never sends it.',
  download: 'Download report',
  keyTitle: 'License key',
  keyBody:
    'Paste a license key to activate it at once, without a restart. It is verified on this server and stored encrypted.',
  keyLabel: 'License key',
  keyHint: 'Starts with eyJ and has three parts separated by dots.',
  activate: 'Activate key',
  replace: 'Replace key',
  activated: 'License key activated.',
  remove: 'Remove key',
  removeConfirm:
    'Remove the uploaded key? Paid features turn off. Your data and all Community features are not affected.',
  removeYes: 'Remove key',
  removeNo: 'Cancel',
  removed: 'License key removed.',
  managedByEnvironment:
    'The key is set by the server environment (KPIVIA_LICENSE_KEY or KPIVIA_LICENSE_FILE). Change it there and restart the server.',
}
