import { ToastRegion } from "./ui/Toast";
import { AppShell } from "./features/shell/AppShell";

// App is the shell: the sidebar and the page the URL names.
export function App() {
  return (
    <ToastRegion>
      <AppShell />
    </ToastRegion>
  );
}
