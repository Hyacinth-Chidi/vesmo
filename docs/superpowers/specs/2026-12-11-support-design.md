# Help and support — design

Approved by the owner on 2026-12-11 ("it look nice") from the mockup
`.superpowers/brainstorm/1887-1796979072/content/support.html`.

## Intent

Customers get answers and can message Vesmo without leaving the app; the
owner answers from the admin panel with the customer and the number in view.
Today "Help and support" only opens an email.

## Goals

- **App:** Account → Help and support opens a Help screen: common questions
  (expandable), then the customer's conversations with status (Replied /
  Waiting for us / Closed) and a green dot on unseen replies, and a "Message
  support" button. A new conversation has a topic (A number or code; Payment
  or vCredits; My account; Something else), an optional number picked from
  recent numbers, and a message. A conversation is a chat with the number
  pinned on top and a reply bar. The Account tab and the Help row show a dot
  when there's an unseen reply. Guests see the questions and "Sign in to
  message support" (plus the support email).
- **Number screen:** "Report a problem" opens a new conversation about that
  number (replacing the one-way note). It still flags the order for review.
- **Admin:** a Support item with a count of conversations needing a reply; an
  inbox (Needs reply / Waiting / Closed) beside the open conversation, with
  the customer (balance, link) and the number (status, link) on the right;
  reply, close and reopen, all audited.
- **Email:** the customer gets an email when support replies; the owner gets
  one when a conversation is opened or a customer writes again.

## Non-goals

Push notifications (with Firebase later), attachments, canned replies,
several admins assigning conversations, customer-side closing.

## Constraints

- A message is 1–4,000 characters; at most 5 open conversations per customer.
- New conversations and customer messages are rate-limited per customer.
- Statuses: `open` (needs a reply from support), `answered` (waiting for the
  customer), `closed`. A customer message on a closed conversation reopens it.
- Deleting an account deletes its support messages (the account-deletion
  promise covers "messages").

## Approaches

1. **Conversations stored in Vesmo's own database** (chosen): fits the admin
   panel, the audit log and account deletion; no third-party data sharing.
2. A hosted help desk (Crisp, Intercom, Zendesk): fast, but another
   processor holding customer data, a monthly cost, and a second admin tool.
3. Email-only with a form: simplest, but no history in the app and no link to
   the number.

## Decided

- Tables `support_threads` (user, topic, optional order, status,
  customer_unread, timestamps) and `support_messages` (thread, author
  customer/support, admin id, body).
- Customer API: `GET/POST /v1/support/threads`, `GET /v1/support/threads/{id}`
  (marks replies seen), `POST /v1/support/threads/{id}/messages`; `/v1/me`
  gains `support_unread`.
- Admin API: `GET /admin/v1/support?status=`, `GET /admin/v1/support/counts`,
  `GET /admin/v1/support/{id}`, `POST …/{id}/messages`, `POST …/{id}/close`,
  `POST …/{id}/reopen`.

## Left to the builder

The exact question-and-answer copy, polling intervals, empty states.
