# Foyer

Foyer is a private member portal for the people who share a set of self-hosted services. It guides an already-provisioned person through onboarding and then gives them one place for their services, status and support.

## People and access

**Member**:
A person with an account in the identity provider who may use the shared services. Members are created and removed outside Foyer, in the infra repo.
_Avoid_: User (ambiguous with per-service accounts), customer, account

**Existing member**:
A **Member** who used the services before Foyer and keeps their current media password.
_Avoid_: Legacy user, adopted user

**Service group**:
An identity-provider group that grants a **Member** access to one or more services and decides which services Foyer shows them.
_Avoid_: Access profile, role

**Trust tier**:
An identity-provider group that decides which agent actions a **Member** may trigger. Independent of **Service groups**.
_Avoid_: Role, permission level

## Onboarding

**Invite**:
A single-use, expiring, revocable link that lets one **Member** start **Onboarding**. Issuing a new one revokes the previous one.
_Avoid_: Invitation code, signup link

**Onboarding**:
The guided steps a **Member** takes after opening an **Invite**: sign in, create a passkey, and, for a new **Member**, set their media password.
_Avoid_: Registration, signup, provisioning

**Media password**:
The password a **Member** uses for the media server and the apps that sign in through it.
_Avoid_: Jellyfin password, app password

## Apps

**Portal**:
The public Foyer app that **Members** use. It holds no admin credentials.
_Avoid_: Frontend, dashboard (the dashboard is one page of the Portal)

**Admin**:
The private Foyer app that holds admin credentials, serves the admin pages, and performs narrow actions on behalf of the **Portal**.
_Avoid_: Backend, control plane
