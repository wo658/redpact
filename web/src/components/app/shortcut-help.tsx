import { useState } from "react";
import { Field, FieldLabel } from "@/components/ui/field";
import { Switch } from "@/components/ui/switch";
import { setSingleKeys, shortcutLabel, singleKeysOn } from "@/hooks/use-shortcuts";

const single = [
  { keys: ["J", "K"], what: "Next or previous worktree" },
  { keys: ["?"], what: "Show this list" },
];

/** ShortcutHelp lists the keyboard shortcuts and turns the single keys on or off. */
export function ShortcutHelp() {
  const [on, setOn] = useState(singleKeysOn);
  const rows = [
    ...(on ? single : []),
    { keys: ["alt+1", "alt+2", "alt+3"].map(shortcutLabel), what: "Overview, Diff or Tests" },
    { keys: [shortcutLabel("mod+Enter")], what: "Move to Merge" },
    { keys: [shortcutLabel("mod+K")], what: "Search pages and worktrees" },
    { keys: [shortcutLabel("mod+B")], what: "Show or hide the sidebar" },
  ];
  return (
    <div className="text-sm">
      <dl>
        {rows.map(({ keys, what }) => (
          <div key={what} className="flex items-center justify-between gap-4 py-1.5">
            <dt>{what}</dt>
            <dd className="flex shrink-0 gap-1">
              {keys.map((key) => (
                <kbd key={key} className="min-w-6 rounded-sm bg-foreground/8 px-1.5 text-center font-sans text-xs leading-5">
                  {key}
                </kbd>
              ))}
            </dd>
          </div>
        ))}
      </dl>
      <Field orientation="horizontal" className="mt-3 border-t pt-4">
        <FieldLabel htmlFor="single-keys">Single-key shortcuts</FieldLabel>
        <Switch
          id="single-keys"
          checked={on}
          onCheckedChange={(value) => {
            setSingleKeys(value);
            setOn(value);
          }}
        />
      </Field>
    </div>
  );
}
