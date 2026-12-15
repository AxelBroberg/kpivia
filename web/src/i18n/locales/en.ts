/** English strings; the source of truth for the translation keys. */
export const en = {
  app: {
    name: 'Kpivia',
    tagline: 'Self-hosted business intelligence',
  },
  shell: {
    skipToContent: 'Skip to content',
    mainNavigation: 'Main',
    openNavigation: 'Open navigation',
    collapseSidebar: 'Collapse sidebar',
    expandSidebar: 'Expand sidebar',
    search: 'Search',
    searchPlaceholder: 'Search or jump to…',
    userMenu: 'Account',
    signedOut: 'Not signed in',
    signInSoon: 'Sign-in arrives with user accounts.',
    profile: 'Profile',
    settings: 'Settings',
    signOut: 'Sign out',
  },
  nav: {
    home: 'Home',
    explore: 'Explore',
    dashboards: 'Dashboards',
    collections: 'Collections',
    charts: 'Charts',
    dataSources: 'Data sources',
    admin: 'Admin',
  },
  theme: {
    label: 'Theme',
    toggle: 'Change theme',
    light: 'Light',
    dark: 'Dark',
    system: 'System',
  },
  language: {
    label: 'Language',
    change: 'Change language',
    en: 'English',
    sv: 'Svenska',
  },
  command: {
    title: 'Command palette',
    description: 'Search for a page or action.',
    placeholder: 'Type a command or search…',
    results: 'Results',
    empty: 'No results found.',
    navigation: 'Go to',
    preferences: 'Preferences',
    themeTo: 'Theme: {{theme}}',
    languageTo: 'Language: {{language}}',
  },
  common: {
    close: 'Close',
    refresh: 'Refresh',
    comingSoon: 'Coming soon',
  },
  home: {
    title: 'Welcome to Kpivia',
    subtitle: 'Explore your data, build dashboards and share insights, all on your own servers.',
    getStarted: 'Get started',
    stepConnect: 'Connect a data source',
    stepConnectHint: 'PostgreSQL, MySQL, SQL Server, ClickHouse, files and more.',
    stepExplore: 'Explore your data',
    stepExploreHint: 'Ask questions with the visual query builder or SQL.',
    stepDashboard: 'Build a dashboard',
    stepDashboardHint: 'Combine charts and share them with your team.',
    server: 'Server',
    serverChecking: 'Checking server version…',
    serverError: 'Could not reach the server: {{message}}',
    serverVersion: 'Version <version>{{version}}</version> (commit {{commit}})',
    serverOnline: 'Online',
    serverOffline: 'Offline',
  },
  pages: {
    charts: {
      title: 'Charts',
      description: 'Every visualisation in the library, drawn from synthetic sample data.',
      patterns: 'Patterns',
      autoTitle: 'Picked automatically',
      autoDescription:
        'No chart type or settings given: the chart follows the shape of the result.',
    },
    explore: {
      title: 'Explore',
      description: 'Ask questions of your data with a visual query builder or SQL.',
      emptyTitle: 'Nothing to explore yet',
      emptyBody: 'Connect a data source first, then start a new question here.',
      action: 'Add a data source',
    },
    dashboards: {
      title: 'Dashboards',
      description: 'Arrange charts and numbers into shareable, interactive views.',
      emptyTitle: 'No dashboards yet',
      emptyBody: 'Dashboards you create or that are shared with you appear here.',
      action: 'Explore data',
    },
    collections: {
      title: 'Collections',
      description: 'Organise questions and dashboards into folders with permissions.',
      emptyTitle: 'No collections yet',
      emptyBody: 'Collections keep related content together and control who can see it.',
      action: 'Go to dashboards',
    },
    dataSources: {
      title: 'Data sources',
      description: 'Databases and files that Kpivia can query.',
      emptyTitle: 'No data sources connected',
      emptyBody:
        'Connect a database or upload a file to start exploring. Credentials are encrypted at rest.',
      action: 'Back to home',
    },
    admin: {
      title: 'Admin',
      description: 'Users, groups, permissions and instance settings.',
      emptyTitle: 'Administration is on its way',
      emptyBody: 'User management, roles and audit logs arrive in the identity milestone.',
      action: 'Back to home',
    },
    notFound: {
      title: 'Page not found',
      body: 'The page you are looking for does not exist or has moved.',
      action: 'Go to the home page',
    },
  },
}

/** Recursively widens string literals so translations can differ. */
type Translations<T> = { [K in keyof T]: T[K] extends string ? string : Translations<T[K]> }

export type Resources = Translations<typeof en>
