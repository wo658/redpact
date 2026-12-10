import type { ReactNode } from "react";

// User-facing messages, grouped by the screen or workflow that presents them.
export const uiCopy = {
  loginDialog: {
    invalidCode: "That doesn't look like the code from the sign-in page. Copy it again.",
    expired: "This sign-in has ended. Start again.",
    missingCode: "Paste the code from the sign-in page first.",
    signInInstructions: (link: ReactNode) => (
      <>
        The Claude sign-in page opens in your browser. <br />
        Sign in, approve, then paste the code the page shows. {link}
      </>
    ),
    codeLabel: "Code from the sign-in page",
    savingToken: (detail: ReactNode) => <>{detail} Storing the token for agents…</>,
    tokenPrivacy: (
      <>
        Redpact keeps the token in config.json and passes it only to the Claude agents it starts. <br />
        It never shows it.
      </>
    ),
  },
  signIn: {
    tokenStored: "Stored · agents sign in with it",
    tokenMissing: "Not stored · agents use your claude login",
    signIn: "Sign in with Claude…",
  },
  runsTab: {
    noAgentRunsYet: "No agent runs yet",
    agentsStartedByRedpactAppearHere: "Agents started by Redpact appear here.",
  },
  tokenDialog: {
    storeTitle: "Store a Claude setup token",
    replaceTitle: "Replace the Claude setup token",
    removeTitle: "Remove the Claude setup token",
    invalidToken: "The runtime refused it: a setup token is one line without spaces.",
    configError: "The runtime could not read or write config.json.",
    missingToken: "Paste the token first.",
    removalInstructions: (
      <>
        Agents Redpact starts sign in with your claude login again. <br />
        Revoke the token in your Claude account if you no longer need it.
      </>
    ),
    storageInstructions: (
      <>
        Create one with <code>claude setup-token</code>. <br />
        Redpact keeps it in <code>config.json</code>, passes it only to the Claude agents it starts, and never shows it again.
      </>
    ),
    replacementInstructions: (
      <>
        This replaces the token agents use now. <br />
        Agents started from now on sign in with the new one.
      </>
    ),
  },
  filesAndDiff: {
    noFileChanges: "No file changes",
  },
  commitInfo: {
    verdictOfTheRunOnThisCommits: "Verdict of the run on this commit's code",
    partOfAgentWork: "Part of agent work",
    noFilesChanged: "No files changed.",
  },
  graphPane: {
    notPushed: "Not pushed",
  },
  historyPage: {
    agentWorktreesAppearHereAlongsideTheirCommits: "Agent worktrees appear here alongside their commits.",
  },
  infraPage: {
    dockerUnavailable: "Install or start a Docker engine: Docker Desktop, OrbStack or colima.",
    noServices: "No services",
    servicesInstructions: (
      <>
        This project lists no services. An agent sets them up with <code>redpact project</code>.
      </>
    ),
    noDiagram: "No architecture diagram yet",
    diagramInstructions: (
      <>
        An agent draws the project's repositories and services as one HTML page.
        <br />
        From a worktree, it submits the page with <code>redpact project diagram &lt;file.html&gt;</code>.
        <br />
        <span>Ask your coding agent to draw one.</span>
      </>
    ),
  },
  reportPage: {
    theReportDidntLoad: "The report didn't load",
    noReportYet: "No report yet",
    waitingForTheAgentsReport: "Waiting for the agent's report.",
    writtenOnOlderCode: "Written on older code",
    theWorktreeChangedAfterThisReportWas: "The worktree changed after this report was written.",
    thisVersionsTextWasNotKept: "This version's text was not kept.",
    aChangeRequestIsOpen: "A change request is open",
  },
  settingsPage: {
    appHelp: (name: string) => `How Redpact builds and starts ${name} for a test that uses it.`,
    openPullRequest: "Open a pull request",
    reportFormat: "HTML or Markdown, as the agent picks",
    missingSettings: "This repository has no settings yet; ask an agent to set Redpact up.",
    settingsSource: (detail: ReactNode, link: ReactNode) => (
      <>
        From {detail}. Change it in {link} or with <code>redpact setup</code>.
      </>
    ),
    defaultTests: (
      <>
        Default tests run with <code>redpact test --full</code>; the others only by name.
      </>
    ),
    noTests: "The settings declare no tests.",
    appTitle: "App under test",
    appStartsItself: "Tests that need the app start it themselves.",
    appPort: (dir: ReactNode) => <>{dir}listens on the PORT Redpact gives it</>,
    portReady: "The port accepts connections",
    hostExecution: "Tests run on this machine, not in a container.",
    containerExecution: "Each run gets a new container on the worktree's volume.",
    sharedWorkspace: "Shared by the project's worktrees",
    ignoredFiles: "Ignored by Git, copied in every run",
    dockerAllowed: "Tests can start containers",
    dockerDenied: "Tests cannot start containers",
    reportsTitle: "Work reports",
    alternateDelivery: "The Report offers the other way second.",
    localValuesTitle: "Local values",
    localValuesSource: (name: ReactNode) => (
      <>
        Kept on this machine for {name}, never in the repository. Set them with <code>redpact env set</code>.
      </>
    ),
    localValuesError: (detail: ReactNode) => <>Could not read them: {detail}</>,
    noLocalValues: "No local values.",
    localValueScope: "Every test of the repository gets it · value hidden",
    layoutHelp: "Sizes you dragged in History, Changes, Report and Agents are kept here.",
    defaultLayout: "Every pane is at its default size.",
    pullRequestsTitle: "Pull requests",
    pushConsent: "The first pull request to an origin asks before it pushes the branch.",
    noPushes: "No pull request has pushed from this browser yet.",
    skillsHelp: (
      <>
        Tells your own coding agent to run <code>redpact guide</code>. Installed for you, it serves every repository.
      </>
    ),
    harnessLimits: (harness: ReactNode) => <>Every agent Redpact starts runs on {harness} under these limits. No setting widens them.</>,
    unreadablePaths: (paths: ReactNode, dataFolder: ReactNode) => (
      <>
        Unreadable to every agent: {paths}
        {dataFolder}.
      </>
    ),
    configError: (detail: ReactNode) => <>Could not read ~/.redpact/config.json: {detail}</>,
    configSource: (
      <>
        From <code>~/.redpact/config.json</code>, for every repository on this machine.
      </>
    ),
    occupiedPort: "Stops the runtime when the port is in use",
    dockerLocation: "Where the Docker CLI looks",
    dockerEngine: "The only engine Redpact uses",
    dockerLookup: "DOCKER_HOST, the docker context, then the usual sockets",
    runtimeScope: "One runtime per user serves the CLI and this app.",
    updateChecked: (when: string) => `Checks once a day for a new release · last checked ${when}`,
    updateNotChecked: "Checks once a day for a new release · not checked yet",
    releaseNotes: (version: string) => `What's new in ${version}`,
    updateFromSource: (
      <>
        Built from source: pull and rebuild the checkout, or install a release with <code>install.sh</code>.
      </>
    ),
    updateRestarting: (version: string) => `Restarting on ${version} once the current runs end…`,
    secretsHelp: "Kept in config.json and named here only.",
    noSecrets: "No secrets stored. Agents sign in with your claude login.",
    hiddenValue: "Value hidden",
    defaultsTitle: "Defaults for repositories",
    defaultsHelp: "A repository's own settings win over these.",
    machineTitle: "Machine check",
  },
  setupPage: {
    noWorktree: "No worktree to set up",
    connectInstructions: (
      <>
        Run <code>redpact test</code> in a repository's worktree and it appears here.
      </>
    ),
    explainSettings: "Explain what my settings do",
    explainFailure: "Why does a test fail under Redpact but not for me?",
    conversationIntro: (name: ReactNode) => (
      <>
        Ask how to get {name}'s tests running under Redpact. <br />
        The agent reads build files, scripts and CI and proposes settings; it changes nothing.
      </>
    ),
    checkDescription: "Runs each test once in this worktree. Nothing is written.",
    keepFailure: "Keep the failing test",
    keepFailures: "Keep the failing tests",
    commitSettings: (name: ReactNode) => (
      <>
        <code>.redpact/settings.json</code> is not committed yet. Commit it so every worktree of {name} gets it.
      </>
    ),
  },
  getStartedPage: {
    cliError: (reason: string) => `Could not ask the claude CLI: ${reason}`,
    repositoryHasRuns: (name: string) => `${name} has runs, so Redpact keeps it.`,
    invalidRepository: (path: string) => `No git repository at ${path}. Give the path of a folder in one.`,
    title: "Get started",
    overview:
      "Redpact runs your tests in your worktrees, with copies of the services they need in Docker.\nIt starts your claude CLI for agents.",
    machineRequirements: (
      <>
        Redpact needs git, and Docker for tests that use databases or other services. <br />
        You can go on without Docker and fix it later.
      </>
    ),
    machineTitle: "This machine",
    cliMissing: "The claude CLI is not installed. Install Claude Code, then check again.",
    storedToken: "Agents sign in with the token Redpact stored.",
    signInRequired: "No token is stored and the claude CLI is not logged in.",
    signInInstructions: (
      <>
        Redpact starts your own claude CLI for its agents. <br />
        Sign in once with your Claude account; Redpact keeps a token for its agents and never calls a model API.
      </>
    ),
    signInTitle: "Sign-in for agents",
    subscriptionHelp: (
      <>
        Uses <code>claude setup-token</code> and your Claude subscription. You can sign out in Settings → App.
      </>
    ),
    missingPath: "Type the path of a folder in a git repository.",
    repositoryInstructions: (
      <>
        Add the git repositories whose tests Redpact should run. <br />
        Redpact reads them; nothing is written until you apply settings in the next step.
      </>
    ),
    repositoryTitle: "Add a repository",
    pathLabel: "Path to a repository or one of its worktrees",
    terminalInstructions: (
      <>
        Or from a terminal, in the repository: <code>redpact connect</code>, which also installs the Redpact skill for your own coding
        agent.
      </>
    ),
    testInstructions: (
      <>
        An agent reads each repository and proposes which tests Redpact runs. <br />
        Check runs each one once; Apply writes <code>.redpact/settings.json</code>.
      </>
    ),
    testsTitle: "Set up tests",
    addRepositoryFirst: "Add a repository first.",
    settingsComplete: "Every repository has settings.",
    nextSteps: (
      <>
        From now on agents run <code>redpact test</code> in their worktrees, and you can review their work from History.
      </>
    ),
    doneTitle: "You're set",
  },
  testsPage: {
    noTestRunYet: "No test run yet",
    theTestsRunWhenTheAgentRuns: "The tests run when the agent runs redpact test in this worktree.",
  },
  askPanel: {
    stopAgent: "Stop the merge agent",
    askAboutReport: "Ask about this report",
    introduction: "An agent reads the worktree and answers. It changes nothing.",
    versionChanged: (reviewed: ReactNode, version: ReactNode) => (
      <>
        This conversation reviewed version {reviewed}. <br />
        The next question starts a new one on version {version}.
      </>
    ),
  },
  changeRequestDialog: {
    instructions: (
      <>
        The agent reads this through <code>redpact status</code> and answers with a new summary.
      </>
    ),
    baseFailure: "· fails on the base too",
    requestPlaceholder: "What should change (optional)",
  },
  pushDialog: {
    confirmation: (branch: ReactNode, remote: ReactNode, baseBranch: ReactNode) => (
      <>
        Redpact will push {branch} to {remote} with your Git credentials and open a pull request into {baseBranch} with your signed-in{" "}
        <code>gh</code>. <br />
        Anyone who can see that repository will see the branch.
      </>
    ),
    consentScope: "You are asked once for this repository and remote.",
  },
  workPage: {
    askAboutThisWork: "Ask about this work",
    askNeedsAReport: "Ask needs a report",
    requestChanges: "Request changes",
    requestAFix: "Request a fix",
  },
  appOffline: {
    cantReachTheRedpactRuntime: "Can't reach the Redpact runtime",
    startItWith: (
      <>
        Start it with <code>redpact serve</code>.
      </>
    ),
  },
  runtimeUpdated: {
    title: "Redpact was updated",
    reloadFor: (version: string) => (
      <>
        The runtime now runs <code>{version}</code>; this page still runs the previous build.
      </>
    ),
  },
  fileViewer: {
    thisFileIsNotInThisCommit: "This file is not in this commit.",
  },
  chips: {
    verdictOfTheRunOnThisCommits: "Verdict of the run on this commit's code",
    workReport: "Work report",
  },
  code: {
    noTextChanges: "No text changes.",
    emptyFile: "Empty file.",
  },
  split: {
    dragToResizeDoubleClickToReset: "Drag to resize, double-click to reset",
  },
} as const;
