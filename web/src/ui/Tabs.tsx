export interface TabLink {
  label: string;
  href: string;
  current?: boolean;
  // The lines a tab's changes add and remove, as a pull request's tab shows them.
  lines?: { added: number; deleted: number };
  // New failures, as a red dot and their count: why the work is blocked,
  // seen before the tab is opened.
  failures?: number;
  // A run under way: its finished tests of all. The tab shows progress, so
  // the page under it needs no heading.
  progress?: { done: number; total: number };
}

// Tabs are links to the pages of one thing (a piece of work, the agents),
// drawn as tabs over the panel they show. Each tab is its own URL.
export function Tabs({ label, panel, tabs }: { label: string; panel: string; tabs: TabLink[] }) {
  return (
    <div className="tabs" role="tablist" aria-label={label}>
      {tabs.map((t) => (
        <a
          key={t.href}
          className={t.current ? "tab is-on" : "tab"}
          role="tab"
          aria-selected={Boolean(t.current)}
          aria-controls={panel}
          href={t.href}
        >
          {t.label}
          {Boolean(t.failures) && (
            <span className="tab-failures" role="img" aria-label={t.failures === 1 ? "1 new failure" : `${t.failures} new failures`}>
              <span className="tab-dot" aria-hidden="true" />
              <span aria-hidden="true">{t.failures}</span>
            </span>
          )}
          {t.progress && (
            <span className="tab-count" aria-label={`${t.progress.done} of ${t.progress.total} tests finished`}>
              {t.progress.done}/{t.progress.total}
            </span>
          )}
          {t.lines && (
            <span className="tab-count tab-lines">
              <span className="add">+{t.lines.added}</span> <span className="del">−{t.lines.deleted}</span>
            </span>
          )}
        </a>
      ))}
    </div>
  );
}
