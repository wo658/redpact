import type { ReactElement } from "react";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";

// A title attribute is drawn by the browser in a window of its own, which on
// macOS can stay above other apps after the pointer left. This one is part of
// the page.
export function BranchTooltip({ branch, children }: { branch: string; children: ReactElement }) {
  return (
    <TooltipProvider delayDuration={500} disableHoverableContent>
      <Tooltip>
        <TooltipTrigger asChild>{children}</TooltipTrigger>
        <TooltipContent sideOffset={6} className="pointer-events-none break-all">
          {branch}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
