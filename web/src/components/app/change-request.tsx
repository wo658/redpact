import { useState } from "react";
import { InlineAlert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Field, FieldLabel } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";

import { useHold } from "./resume";

// ChangeRequest records changes a person asks for on the report under review;
// the agent reads them in `redpact status`.
export function ChangeRequest({
  open,
  onOpenChange,
  onSend,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSend: (body: string) => Promise<void>;
}) {
  const [body, setBody] = useState("");
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  useHold(!!body.trim());
  async function send() {
    const text = body.trim();
    if (!text || pending) {
      return;
    }
    setPending(true);
    setFailed(false);
    try {
      await onSend(text);
      setBody("");
      onOpenChange(false);
    } catch {
      setFailed(true);
    } finally {
      setPending(false);
    }
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Request changes</DialogTitle>
          <DialogDescription>Redpact records this on the report. The agent reads it with redpact status.</DialogDescription>
        </DialogHeader>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            void send();
          }}
        >
          <Field>
            <FieldLabel htmlFor="change-request">What should change</FieldLabel>
            <Textarea id="change-request" className="min-h-28" disabled={pending} value={body} onChange={(e) => setBody(e.target.value)} />
          </Field>
          {failed && <InlineAlert>Couldn’t send the request.</InlineAlert>}
          <DialogFooter>
            <Button type="submit" disabled={pending || !body.trim()}>
              Send request
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
