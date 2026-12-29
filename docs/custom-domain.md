# Custom domain attachments

`convex:index:CustomDomain` owns one deployment/destination/hostname attachment.
It does **not** provision DNS or trigger revalidation during preview or refresh.
Use `convexCloud` for API traffic and `convexSite` for HTTP actions. Configure
and verify DNS separately using Convex's instructions.

Hostnames use lowercase ASCII/punycode without a trailing dot. URLs, ports,
credentials, wildcards, and IP addresses are not hostname inputs. Import uses:

```text
v1/domain/<deployment-name>/<convexCloud-or-convexSite>/<canonical-hostname>
```

Creation refuses an already attached hostname rather than silently adopting
another resource's attachment; use explicit import for an existing object.
Deployment, destination, or hostname changes require replacement. Moving the
same hostname uses delete-before-create and can cause downtime. A new hostname
can be created before deleting the old one. Read-only target listings check
known conflicts before replacement; Convex remains authoritative for global
ownership and concurrent changes. The API provides no account-wide hostname
ownership lookup, so preview cannot guarantee global availability.

Reads/import/deletion use the exact tuple. Duplicate exact attachments or a
listing with an unexpected deployment association fail safely. Deletion never
removes unrelated domains. Confirmed absent tuples/parents are idempotent;
forbidden/transient reads are errors, not absence.

The create response is bodyless. Once accepted, partial state retains the
tuple ID if the follow-up metadata read fails. Repair reads metadata without
creating another attachment or performing DNS validation.

`verificationTime` and `verified` reflect authoritative API metadata, not
provider-owned DNS state. Pending verification is not an error, and creation
does not wait indefinitely for external DNS changes. These outputs do not
guarantee endpoint readiness. Revalidation is a separate, explicitly triggered
management operation.
