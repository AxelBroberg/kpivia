# Data policies: row- and column-level security

Administrators (permission `policies.manage`) restrict which rows and columns of the semantic layer each user sees. Policies are enforced by the SQL compiler for every semantic query, whether it comes from the query builder, the API, a dashboard, an alert or an export; see [ADR-0007](../adr/0007-data-policies-in-the-compiler.md).

## Example

```yaml
row_policies:
  # Sales staff see the customers in their own countries...
  - name: own_customers
    model: customers
    groups: [sales]            # whom it restricts; empty = everyone
    exempt_groups: [managers]  # never restricted by it
    filters:
      - { dimension: country, op: in, user_attribute: country }
  # ...and their orders. A filter may use a joined model's dimension.
  - name: own_orders
    model: orders
    groups: [sales]
    filters:
      - { dimension: customers.country, op: in, user_attribute: country }
  - name: no_cancelled
    model: orders
    exempt_groups: [finance]
    filters:
      - { dimension: status, op: neq, values: [cancelled] }

column_policies:
  - name: mask_emails
    pii: [email]       # every dimension tagged pii: email, in every model
    action: mask       # NULL in results
    exempt_groups: [support]
  - name: no_names
    model: customers
    dimensions: [name]
    action: deny       # queries selecting it are refused
```

## Row policies

- A row policy applies whenever its model takes part in a query: selected, filtered, or joined to reach another model. All applicable policies, and all filters of a policy, are ANDed.
- Attach a policy to **every** model that holds rows to protect. A policy on `customers` does not restrict a query that only reads `orders`; give `orders` its own policy, filtering on `customers.country` if needed.
- Filters use the operators of model filters with fixed `values`, or take the values from the user's attribute `user_attribute` (ops `eq`/`in` or `neq`/`not_in`). User attributes are managed with users and groups. A user without the attribute, or with no values for it, sees **no rows**.
- Values are always bound parameters, never part of the SQL text.

## Column policies

- `mask` returns NULL for the dimension; `deny` refuses any query that selects it.
- Either way, filtering or segmenting on a protected dimension, and any measure that aggregates its column or filters on it, is refused (filters reveal values).
- Protection follows source columns: any other dimension of the model reading the same column (`column:` or `expr:`) is protected too.

## Who is restricted

A policy restricts a user unless the user is an administrator (unrestricted), or in one of its `exempt_groups`, or the policy has `groups` and the user is in none of them.

## Native SQL

Raw SQL cannot be policed, so a user restricted by any policy on a data source cannot run native SQL on it, whatever their roles (`semantic.Restricts`).

## Storage and validation

All policies form one versioned document, saved as a whole with optimistic concurrency; every saved version is kept. Policies are validated against the models when saved, and model changes are validated against the policies, so renaming or removing a protected dimension or model fails until the policies are updated.

## HTTP API

`GET` and `PUT /api/v1/semantic/policies` (permission `policies.manage`) read and replace the policies; `PUT` sends the `version` last read (0 for the first save). Invalid policies are a 422 problem with code `invalid_policies` and an `issues` array. Each save is recorded in the audit log as `semantic.policies.update`.
