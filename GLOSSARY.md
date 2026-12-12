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
A level, ordered from lowest to highest, that decides which agent actions a **Member** may trigger. A Member holds a tier through an identity-provider group that the **Service catalog** maps to it. Independent of **Service groups**.
_Avoid_: Role, permission level

**Service catalog**:
The deployer's list of the services Foyer shows, which **Service groups** see each one, and which groups grant which **Trust tiers**.
_Avoid_: App list, service config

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

## Status

**Service status**:
Whether a service in the **Service catalog** is working for **Members** right now, as seen from outside by the uptime checker: up, down, under maintenance, or unknown.
_Avoid_: Health, uptime

**Notice**:
A dated message from an admin to **Members** about planned maintenance or an incident, optionally limited to some services. It expires at its end time.
_Avoid_: Announcement, banner, alert, maintenance notice (a Notice may also be about an incident)

## Media

**Request**:
A **Member**'s ask for a movie or show to be added to the media server, tracked in the requests app until it is available. Whether it is allowed and approved is decided by the requests app, never by Foyer.
_Avoid_: Order, ticket, media request

## Apps

**Portal**:
The public Foyer app that **Members** use. It holds no admin credentials.
_Avoid_: Frontend, dashboard (the dashboard is one page of the Portal)

**Admin**:
The private Foyer app that holds admin credentials, serves the admin pages, and performs narrow actions on behalf of the **Portal**.
_Avoid_: Backend, control plane
