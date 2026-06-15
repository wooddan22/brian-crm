# Feature: User Management

## Artifact Metadata
- Feature Directory: `docs/user-management/`
- Source Research Brief: Not provided
- Output File: `docs/user-management/requirements.md`

## Summary
Add role-based user management so super admins can manage users and email invitations while normal users can maintain their own profile. The feature supports two roles, hard deletion, SMTP2GO-backed invites, and immediate access revocation for disabled users.

## Users
- Super admins manage all application users, invite new users, edit roles and profiles, disable users, promote other super admins, and hard-delete user records.
- Normal users access the application as active users and can edit only their own profile details.

## Requirements
- The application must support exactly two roles for this feature: `super_admin` and `user`.
- Super admins must be able to view all users in a user management interface.
- Super admins must be able to create, read, update, and hard-delete users.
- Super admins must be able to invite users by email.
- Invitation email delivery must use SMTP2GO.
- Invite links must expire 7 days after creation.
- Super admins must be able to resend and revoke pending invitations.
- Invited users must be able to complete account setup through a valid invite link.
- User records for v1 must include `email`, `name`, `company`, `phone`, `notes`, and `active`.
- Super admins must be able to edit a user's profile fields, role, and active status.
- Normal users must be able to edit their own `name`, `company`, `phone`, and `notes`.
- Normal users must not be able to view or manage other users.
- Super admins must be able to promote another active user to `super_admin`.
- The system must prevent deleting, disabling, or demoting the last active super admin.
- Disabling a user by setting `active` to false must immediately sign that user out and block protected application access.
- Duplicate user or pending invitation emails must be rejected with a clear error.
- User-management authorization must be enforced server-side, not only by frontend visibility.

## Acceptance Criteria

### AC-1: Super Admin Views Users
- Given I am authenticated as a super admin
- When I open user management
- Then I can see all users with email, name, company, phone, role, active status, and available actions

### AC-2: Invite User
- Given I am authenticated as a super admin
- When I invite a user with a valid email address
- Then the system creates a pending invite and sends the invite email through SMTP2GO

### AC-3: Invite Expiration
- Given an invite was created more than 7 days ago
- When the invite link is opened
- Then the system blocks account setup and shows that the invite is expired

### AC-4: User Accepts Invite
- Given I have a valid invite link
- When I complete account setup
- Then my user account becomes active and the invite cannot be reused

### AC-5: Super Admin Edits User
- Given I am authenticated as a super admin
- When I edit a user's profile fields, role, or active status
- Then the system saves the change and reflects it in user management

### AC-6: Normal User Edits Own Profile
- Given I am authenticated as a normal user
- When I edit my own name, company, phone, or notes
- Then the system saves those profile changes

### AC-7: Normal User Cannot Manage Others
- Given I am authenticated as a normal user
- When I attempt to view, edit, invite, disable, promote, or delete another user
- Then the system denies the action

### AC-8: Hard Delete User
- Given I am authenticated as a super admin
- When I delete a user
- Then the user record is permanently removed from the system

### AC-9: Disable User
- Given I am authenticated as a super admin
- When I set a user's `active` value to false
- Then the user is signed out immediately and cannot access protected app functionality

### AC-10: Protect Last Super Admin
- Given there is only one active super admin
- When I attempt to delete, disable, or demote that account
- Then the system blocks the action

### AC-11: Promote Super Admin
- Given I am authenticated as a super admin
- When I change another active user's role to `super_admin`
- Then that user receives super admin permissions

### AC-12: Duplicate Email Protection
- Given a user or pending invite already exists for an email address
- When I invite or create a user with that same email
- Then the system rejects the action with a clear error

## Edge Cases & Constraints
- Invite links must be single-use.
- Expired or revoked invite links must not activate accounts.
- Disabling a user must invalidate active sessions immediately.
- Hard deletion must account for related data ownership or foreign key constraints during implementation planning.
- The last active super admin must remain protected even when multiple user-management actions happen concurrently.
- Email comparisons should be normalized consistently to prevent duplicate accounts with case-only differences.

## Out of Scope
- Audit logging for user-management actions.
- More than two roles.
- Granular permissions beyond `super_admin` and `user`.
- Soft delete, archive, or recoverable deletion behavior.
- User-management behavior for teams, groups, departments, or organizations.

## Open Questions
- Which authentication/session mechanism should back account login and immediate session revocation?
- What exact account setup fields are required when an invited user accepts an invite?
- Should hard deletion be blocked when the user owns domain records, or should related records cascade/null out?
- What SMTP2GO credentials and sender identity will be used in each environment?

## Research Attribution
- From research brief: None.
- From stakeholder interview: Roles, CRUD scope, SMTP2GO invitation delivery, hard delete behavior, normal user self-profile editing, v1 user fields, 7-day invite expiry, super admin promotion, no audit logs, and immediate sign-out for disabled users.

## Status
[ ] Draft  [x] Reviewed  [x] Approved
