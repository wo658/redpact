import type { Changes } from "@/api/generated/git";
import type { Resolution } from "@/api/generated/report";
import { InlineAlert } from "@/components/ui/alert";
import { FileDiff } from "./file-diff";
import { imageUrl, useResource, type Read } from "./resource";

// ConflictResolution shows what the merge agent wrote to merge the target
// into this branch: each file from the conflict Git left to its resolution.
export function ConflictResolution({
  resolution,
  repoId,
  read,
  open,
}: {
  resolution: Resolution;
  repoId: string;
  read: Read;
  open: boolean;
}) {
  const changes = useResource<Changes>(
    read,
    "repos/" + encodeURIComponent(repoId) + "/commits/" + encodeURIComponent(resolution.commit) + "/resolution",
    0,
  );
  const title = (resolution.conflicts.length ? "Conflicts resolved with " : "Tests fixed after merging ") + resolution.into;
  return (
    <section aria-label={title} className="flex flex-col gap-3 text-sm">
      <h2 className="font-medium">
        {title} <code className="text-xs font-normal text-muted-foreground">{resolution.commit.slice(0, 7)}</code>
      </h2>
      {changes.failed ? (
        <InlineAlert>Couldn’t load the resolution.</InlineAlert>
      ) : !changes.data ? (
        <p className="text-muted-foreground">Loading changes…</p>
      ) : (
        changes.data.files.map((file) => (
          <FileDiff
            key={file.path}
            file={file}
            initial={open}
            stat={changes.data?.stats?.find((stat) => stat.path === file.path)}
            imageSource={(blob) => imageUrl(repoId, blob)}
          />
        ))
      )}
    </section>
  );
}
