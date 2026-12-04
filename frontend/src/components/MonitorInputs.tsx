import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { ArrowClockwise16Regular, ArrowUndo16Regular, Checkmark16Regular, PlugConnected20Regular, Warning16Regular } from "@fluentui/react-icons";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { fieldClass } from "@/components/MonitorDetails";
import { describeError } from "@/lib/errors";
import { InputService } from "../../bindings/github.com/nycholasmarques/screenops/services";
import type { InputTestView, InputView, MonitorInputsView } from "../../bindings/github.com/nycholasmarques/screenops/services/models";

/** Go event (services/input_service.go) with an InputTestView. */
const EVENT_INPUT_TEST = "input:test";

const hex = (v: number) => `0x${v.toString(16).toUpperCase().padStart(2, "0")}`;

function inputLabel(inputs: InputView[], value: number): string {
  const i = inputs.find((x) => x.value === value);
  return i?.name || i?.standardName || hex(value);
}

/** Seconds left until the deadline, updated every second. */
function useCountdown(deadline?: string): number | undefined {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!deadline) return;
    const t = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(t);
  }, [deadline]);
  if (!deadline) return undefined;
  return Math.max(0, Math.ceil((Date.parse(deadline) - now) / 1000));
}

function NameField({ monitorId, input, onSaved, onError }: { monitorId: string; input: InputView; onSaved: () => void; onError: (e: string) => void }) {
  const [value, setValue] = useState(input.name ?? "");
  useEffect(() => setValue(input.name ?? ""), [input.name]);
  const save = () => {
    if (value.trim() === (input.name ?? "")) return;
    InputService.SetInputName(monitorId, input.value, value)
      .then(onSaved)
      .catch((err: unknown) => {
        setValue(input.name ?? "");
        onError(describeError(err).what);
      });
  };
  return (
    <input
      aria-label={`Name of input ${input.standardName || hex(input.value)}`}
      className={fieldClass}
      maxLength={40}
      placeholder={input.current ? "e.g. This PC" : "e.g. Console, Notebook"}
      value={value}
      onChange={(e) => setValue(e.target.value)}
      onBlur={save}
      onKeyDown={(e) => {
        if (e.key === "Enter") (e.target as HTMLInputElement).blur();
        if (e.key === "Escape") setValue(input.name ?? "");
      }}
    />
  );
}

/**
 * Inputs of one monitor over DDC/CI (experimental): a name
 * per input the monitor declares, and Test, which switches and comes back to
 * this PC after 10 s unless the user keeps it (the backend switches back).
 */
export function MonitorInputs({ monitorId }: { monitorId: string }) {
  const [view, setView] = useState<MonitorInputsView>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string>();
  const [test, setTest] = useState<InputTestView>();
  const [busy, setBusy] = useState(false);
  const left = useCountdown(test?.state === "running" ? test.deadline : undefined);

  // Only the latest read may fill the card: a slow read of the monitor
  // selected before must not land on this one.
  const latest = useRef(0);
  const load = useCallback(() => {
    const id = ++latest.current;
    setLoading(true);
    setError(undefined);
    InputService.MonitorInputs(monitorId)
      .then((v) => {
        if (id !== latest.current) return;
        setView(v);
        if (v.test) setTest(v.test);
      })
      .catch((err: unknown) => {
        if (id === latest.current) setError(describeError(err).what);
      })
      .finally(() => {
        if (id === latest.current) setLoading(false);
      });
  }, [monitorId]);

  useEffect(() => {
    setView(undefined);
    setTest(undefined);
    load();
  }, [load]);

  useEffect(
    () =>
      Events.On(EVENT_INPUT_TEST, (ev) => {
        const t = ev.data as InputTestView;
        if (t.monitorId !== monitorId) return;
        setTest(t);
        // The outcome says which input shows now: no new DDC/CI read, which
        // right after a switch can get a garbled reply.
        const now = t.state === "reverted" ? t.from : t.state === "kept" ? t.to : undefined;
        if (now !== undefined)
          setView(
            (v) =>
              v && {
                ...v,
                inputs: (v.inputs ?? []).map((i) => ({
                  ...i,
                  current: i.value === now,
                })),
              },
          );
      }),
    [monitorId],
  );

  const run = (p: Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    p.catch((err: unknown) => setError(describeError(err).what)).finally(() => setBusy(false));
  };

  const inputs = view?.inputs ?? [];
  const running = test?.state === "running" || test?.state === "reverting";

  return (
    <Card className="flex flex-col gap-3 p-4 lg:col-start-2">
      <div className="flex items-center gap-2">
        <PlugConnected20Regular className="text-text-muted" aria-hidden />
        <h3 className="font-semibold">Inputs</h3>
        <span className="rounded-xs border border-border px-1.5 text-[11px] text-text-muted">Experimental</span>
      </div>

      {loading && !view && <p className="text-sm text-text-muted">Asking the monitor over DDC/CI… this takes a few seconds.</p>}
      {error && (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      )}

      {view && !view.supported && <p className="text-sm text-text-muted">{view.reason} Switch inputs with the monitor's own buttons.</p>}
      {((view && !view.supported) || (error && !view)) && (
        <Button size="sm" className="self-start" disabled={loading || running} onClick={load}>
          <ArrowClockwise16Regular aria-hidden />
          {loading ? "Asking the monitor…" : "Try again"}
        </Button>
      )}

      {view?.supported && view.markedUnsupported && (
        <div className="flex flex-col gap-2 text-sm text-text-muted">
          <p>Input switching is hidden for this monitor: it did not switch when tested.</p>
          <Button size="sm" className="self-start" disabled={busy} onClick={() => run(InputService.SetInputsUnsupported(monitorId, false).then(load))}>
            Show again
          </Button>
        </div>
      )}

      {view?.supported && !view.markedUnsupported && (
        <>
          <p className="text-xs text-text-subtle">
            Name what is connected to each input. <em>Test</em> switches the monitor, then back to this PC after 10 seconds unless you keep it. Names in brackets come from the
            standard and may not match the labels on the monitor.
          </p>
          <ul className="flex flex-col gap-2">
            {inputs.map((i) => (
              <li key={i.value} className="flex flex-col gap-1">
                <span className="flex items-center gap-2 text-xs text-text-muted">
                  [{i.standardName || "unknown"}] {hex(i.value)}
                  {i.current && <span className="text-accent">· showing now</span>}
                </span>
                <div className="flex gap-2">
                  <NameField monitorId={monitorId} input={i} onSaved={load} onError={setError} />
                  <Button size="sm" disabled={busy || running || i.current} onClick={() => run(InputService.TestInput(monitorId, i.value).then(setTest))}>
                    Test
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        </>
      )}

      {test?.state === "reverting" && (
        <p role="status" className="rounded-md border border-border-strong bg-surface p-3 text-sm">
          Switching back to <strong>{inputLabel(inputs, test.from)}</strong>…
        </p>
      )}
      {test && test.state === "running" && (
        <div role="status" className="flex flex-col gap-2 rounded-md border border-border-strong bg-surface p-3 text-sm">
          <p>
            Showing <strong>{inputLabel(inputs, test.to)}</strong>. Back to {inputLabel(inputs, test.from)} in {left ?? "…"} s.
          </p>
          <div className="flex gap-2">
            <Button size="sm" variant="accent" disabled={busy} onClick={() => run(InputService.KeepInput().then(setTest))}>
              <Checkmark16Regular aria-hidden />
              Keep
            </Button>
            <Button size="sm" disabled={busy} onClick={() => run(InputService.RevertInput().then(setTest))}>
              <ArrowUndo16Regular aria-hidden />
              Switch back now
            </Button>
          </div>
        </div>
      )}
      {test?.state === "not-switched" && (
        <div role="alert" className="flex flex-col gap-2 rounded-md border border-warning/40 p-3 text-sm">
          <p className="flex items-start gap-2 text-warning">
            <Warning16Regular className="mt-0.5 shrink-0" aria-hidden />
            The monitor did not switch. {test.message}
          </p>
          <Button size="sm" className="self-start" disabled={busy} onClick={() => run(InputService.SetInputsUnsupported(monitorId, true).then(load))}>
            Hide inputs for this monitor
          </Button>
        </div>
      )}
      {test?.state === "revert-failed" && (
        <p role="alert" className="text-sm text-danger">
          {test.message}
        </p>
      )}
      {test?.state === "kept" && <p className="text-sm text-text-muted">The monitor stays on {inputLabel(inputs, test.to)}.</p>}
      {test?.state === "reverted" && <p className="text-sm text-text-muted">Back on {inputLabel(inputs, test.from)}.</p>}
    </Card>
  );
}
