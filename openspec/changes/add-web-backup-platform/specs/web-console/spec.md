## Purpose

Defines the browser console served by the application — its pages, its square "backup console" layout, its themes
and its language.

## ADDED Requirements

### Requirement: Console served by the application

The system SHALL serve the console as a single-page application from the same binary and address as the API, with
every script, style, font and icon delivered by the application itself.

#### Scenario: Offline network

- **WHEN** the console is opened on a network with no internet access
- **THEN** it loads and works completely, with no request to another host

#### Scenario: Deep link

- **WHEN** a browser opens a console route directly, such as `/jobs`
- **THEN** the application answers with the console and that page is shown

### Requirement: Pages

The system SHALL offer a sign-in page and, once signed in, the pages Dashboard, Servers, Storage, Jobs, Runs,
Backups, Users, Audit and Settings, reachable from a persistent navigation that lists only the pages the user's
role allows.

#### Scenario: Navigation

- **WHEN** a signed-in user picks a page in the navigation
- **THEN** the page opens without a full reload and the navigation marks it as current

#### Scenario: Page not allowed for the role

- **WHEN** a user opens the address of a page their role does not allow
- **THEN** the console shows the dashboard instead

#### Scenario: Not signed in

- **WHEN** a user opens any page without a session
- **THEN** the sign-in page is shown, and the requested page opens after signing in

### Requirement: Dashboard

The system SHALL show on the dashboard the number of servers, jobs and stored backups, the total stored size, the
runs of the last 24 hours by status, the latest runs and the next scheduled runs.

#### Scenario: Recent failure

- **WHEN** a run failed in the last 24 hours
- **THEN** the dashboard shows the failure count and the run in the latest-runs list with a link to its detail

### Requirement: Square backup-console layout

The system SHALL present the console in a dense layout with square corners: a header bar, a side navigation, a
toolbar of actions above each table, tables as the main content and a status colour for every run and database
state.

#### Scenario: Corners

- **WHEN** any page is rendered in any theme
- **THEN** panels, buttons, inputs, badges and dialogs have square corners

#### Scenario: Status is not colour alone

- **WHEN** a status is shown
- **THEN** it carries a text label next to its colour

### Requirement: Full HD, QHD and 4K screens

The system SHALL lay out the console for desktop screens of 1920×1080, 2560×1440 and 3840×2160 pixels, using the
available width for content and scaling text and controls so that they stay readable at each size.

#### Scenario: Full HD

- **WHEN** a list page is shown in a window 1920 pixels wide
- **THEN** the table fits without a horizontal scrollbar and every column is visible

#### Scenario: QHD and 4K

- **WHEN** the same page is shown in a window 2560 or 3840 pixels wide
- **THEN** the content uses the extra width, and text and controls are larger than at 1920 pixels

#### Scenario: Narrower window

- **WHEN** the window is narrower than 1920 pixels
- **THEN** the console stays usable, hiding secondary columns before showing a horizontal scrollbar

### Requirement: Forms in modal dialogs

The system SHALL open every create and edit form in a modal dialog over the list it belongs to, with the top of
the dialog 5% of the window height below the top of the window.

#### Scenario: Creating a record

- **WHEN** a user starts creating or editing a server, destination, job or user
- **THEN** the form opens in a modal dialog and the list stays visible behind it

#### Scenario: Dialog position

- **WHEN** a modal dialog is open in a window of any supported size
- **THEN** its top edge is 5% of the window height below the top of the window

#### Scenario: Tall form

- **WHEN** a form is taller than the space below that position
- **THEN** the dialog's content scrolls inside it, and its title and action buttons stay visible

#### Scenario: Validation error

- **WHEN** the API refuses a form
- **THEN** the dialog stays open with the typed values and shows the reason at the field it concerns

#### Scenario: Saved

- **WHEN** a form is saved
- **THEN** the dialog closes, the list shows the change and a notification confirms it

### Requirement: Themes

The system SHALL offer a choice of themes, including a light theme, a dark theme and a high-contrast theme, and
SHALL remember the choice in the browser.

#### Scenario: Switching the theme

- **WHEN** a user picks another theme
- **THEN** the whole console changes at once, and the same theme is used on the next visit

#### Scenario: First visit

- **WHEN** a user opens the console for the first time
- **THEN** the light or dark default follows the browser's colour-scheme preference

### Requirement: One file per theme over a shared contract

The system SHALL define each theme in its own file that only assigns values to a shared set of named colour and
size roles, so that adding a theme requires no change to any page or component.

#### Scenario: Adding a theme

- **WHEN** a developer adds a theme file and registers its name
- **THEN** the theme appears in the theme picker and styles every page

#### Scenario: Theme overrides only roles

- **WHEN** a theme file is inspected
- **THEN** it contains only values for the roles of the contract, scoped to that theme

### Requirement: Language

The system SHALL show the console in English or Brazilian Portuguese, following the browser's language on the first
visit and the user's choice afterwards.

#### Scenario: Portuguese browser

- **WHEN** a browser set to `pt-BR` opens the console for the first time
- **THEN** the console is shown in Portuguese

#### Scenario: Every text is translated

- **WHEN** the translation check runs
- **THEN** every text used by the console has a Portuguese entry

### Requirement: Feedback and confirmation

The system SHALL confirm destructive actions in its own dialog and report the result of every action in a toast
notification, without native browser dialogs.

#### Scenario: Toast

- **WHEN** an action succeeds or fails
- **THEN** a toast states the result, disappears by itself after a few seconds when it is a success, and stays until
  dismissed when it is an error

#### Scenario: Deleting a record

- **WHEN** a user asks to delete a server, job, destination or backup
- **THEN** a confirmation dialog names the record, and nothing is deleted until the user confirms

#### Scenario: Failed action

- **WHEN** an action is refused by the API
- **THEN** the reason is shown in a notification

### Requirement: Keyboard and screen-reader access

The system SHALL make every action reachable by keyboard with a visible focus indicator, and SHALL label form
fields and icon-only buttons.

#### Scenario: Dialog focus

- **WHEN** a dialog opens
- **THEN** focus moves into it, Escape closes it, and focus returns to the control that opened it
