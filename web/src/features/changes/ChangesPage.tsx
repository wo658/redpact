import { useChanges } from "../../api/queries";
import { Status } from "../../ui/status";
import { ChangedFiles } from "./FilesAndDiff";

// ChangesPage: the files a worktree's branch committed since it left the
// base, compared with that fork point, as the merge would bring them. file
// opens on one of them, as a report links to it.
export function ChangesPage({ checkoutId, file }: { checkoutId: string; file?: string }) {
  const { data, loading, error } = useChanges(checkoutId);
  return data ? <ChangedFiles key={file} data={data} file={file} /> : <Status loading={loading} error={error} />;
}
