# 41. Uploading files has its own permission

Date: 2026-12-22

## Status

Accepted

## Context

Uploading, previewing and deleting files in an uploads data source needed
`datasources.manage`, which only Admins hold and which also allows changing any
connection and its stored credentials. Analysts could not upload.

## Decision

A new permission `uploads.write` guards the upload endpoints (`uploadFile`,
`previewUpload`, `beginUpload`, `writeUploadPiece`, `dropUpload`). The built-in
Analyst role (and so Editor and Admin) holds it. Every call still needs an
**edit** grant on the target data source, so holding the permission alone
uploads nowhere. Creating, changing and deleting data sources stays under
`datasources.manage`.

## Consequences

- An Admin creates an uploads source and grants analysts or a group edit access;
  analysts can then upload to it.
- Built-in roles take permissions from code, so existing installs get the change
  on upgrade. Custom roles must add `uploads.write` themselves.
- The public demo grants its accounts only view access, so visitors still cannot
  upload there.
