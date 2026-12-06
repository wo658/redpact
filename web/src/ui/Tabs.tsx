export interface TabLink {
  label: string;
  href: string;
  current?: boolean;
  count?: number;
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
          {t.count !== undefined && <span className="tab-count">{t.count}</span>}
        </a>
      ))}
    </div>
  );
}
