import type { ReactNode } from "react";

// PageHeader heads a page that is not one piece of work: its title, and on
// the right the page's controls (a repository picker, an action).
export function PageHeader({ title, description, children }: { title: string; description?: string; children?: ReactNode }) {
  return (
    <header className="ph">
      <div className="ph-text">
        <h1 className="t-title">{title}</h1>
        {description && <span className="t-meta">{description}</span>}
      </div>
      {children && <div className="ph-actions">{children}</div>}
    </header>
  );
}
