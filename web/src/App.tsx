import { ToastRegion } from "./ui/Toast";
import { AppShell } from "./features/shell/AppShell";

// App is the shell: the sidebar and the page the URL names. `sample` marks a
// build on mock data, such as the hosted demo, so no one takes it for theirs.
export function App({ sample = false }: { sample?: boolean }) {
  return (
    <ToastRegion>
      <AppShell sample={sample} />
    </ToastRegion>
  );
}
