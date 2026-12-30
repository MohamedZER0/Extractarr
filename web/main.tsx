import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import * as Dialog from "@radix-ui/react-dialog";
import {
  LayoutDashboard,
  FolderOpen,
  ListOrdered,
  History,
  LogOut,
  ArrowUpRight,
  ArrowDownToLine,
  Folder,
  File,
  FileArchive,
  Search,
  RefreshCw,
  ChevronRight,
  HardDrive,
  CheckCircle2,
  AlertCircle,
  X,
  Menu,
  ArrowLeft,
  Grid2x2,
  List,
  Eye,
  EyeOff,
  LockKeyhole,
  Layers,
  Activity,
} from "lucide-react";
import "./style.css";
type Item = {
  Name: string;
  Format: string;
  Dir: boolean;
  Size: number;
  Modified: number;
  Parts: string[] | null;
  Missing: boolean;
};
type Job = {
  Name: string;
  ID: number;
  State: string;
  Path: string;
  Dest: string;
  Start: number;
  End: number;
  File: string;
  Done: number;
  Total: number;
  Message: string;
};
const pages = ["Dashboard", "File Browser", "Extraction Queue", "History"];
const icons = [LayoutDashboard, FolderOpen, ListOrdered, History];
const bytes = (n: number) => {
  let i = 0;
  while (n >= 1024 && i < 5) {
    n /= 1024;
    i++;
  }
  return (
    Number(n.toFixed(1)) + " " + ["B", "KiB", "MiB", "GiB", "TiB", "PiB"][i]
  );
};
const duration = (s: number) =>
  s < 60
    ? Math.floor(s) + "s"
    : Math.floor(s / 60) + "m " + Math.floor(s % 60) + "s";
const brand = (
  <strong className="flex items-center gap-3 text-xl">
    <img width="35" src={new URL("./logo.svg", import.meta.url).href} />
    Extractarr
  </strong>
);
function Password({
  value,
  set,
  label,
}: {
  value: string;
  set: (s: string) => void;
  label: string;
}) {
  const [show, toggle] = useState(false);
  return (
    <label>
      {label}
      <span className="field">
        <input
          autoComplete="off"
          type={show ? "text" : "password"}
          value={value}
          onChange={(e) => set(e.target.value)}
        />
        <button
          aria-label="Toggle visibility"
          type="button"
          onClick={() => toggle(!show)}
        >
          {show ? <EyeOff /> : <Eye />}
        </button>
      </span>
    </label>
  );
}
function App() {
  const [auth, login] = useState<boolean>(),
    [page, go] = useState(0),
    [menu, open] = useState(false),
    [jobs, update] = useState<Job[]>([]),
    [error, warn] = useState(""),
    [path, visit] = useState(""),
    [entries, list] = useState<Item[]>([]),
    [free, space] = useState<number>(),
    [search, filter] = useState(""),
    [only, archives] = useState(false),
    [grid, tiles] = useState(false),
    [sort, order] = useState("Name"),
    [selected, select] = useState<Item[]>([]),
    [dialog, confirm] = useState<Item[] | Job>(),
    [password, set] = useState(""),
    [here, mode] = useState(false),
    [busy, wait] = useState(false);
  async function api(route: string, data: object = {}) {
    const r = await fetch("/api/" + route, {
      method: "POST",
      headers: { "X-Extractarr": "1", "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
    if (r.status === 401) login(false);
    if (!r.ok)
      throw Error(
        r.status === 401
          ? "Sign in to continue"
          : r.status === 429
            ? "Try again in one minute"
            : "Request failed. Check permissions and refresh.",
      );
    return r.json();
  }
  const report = (e: Error) => warn(e.message);
  async function refresh() {
    const j = await api("jobs");
    update((j || []).reverse());
    login(true);
  }
  useEffect(() => {
    if (auth === false) {
      close();
      return;
    }
    if (auth === undefined) {
      refresh().catch(report);
      return;
    }
    const events = new EventSource("/api/events");
    events.onmessage = (e) => update((JSON.parse(e.data) || []).reverse());
    events.onerror = () => refresh().catch(report);
    return () => events.close();
  }, [auth]);
  async function load(p: string) {
    try {
      let r = await api("files", { Path: p });
      visit(p);
      list(r.items);
      space(r.free);
      select([]);
      filter("");
      warn("");
    } catch (e) {
      report(e as Error);
    }
  }
  useEffect(() => {
    if (auth) load("");
  }, [auth]);
  function show(n: number) {
    go(n);
    open(false);
    warn("");
    if (n === 1) load(path);
  }
  function close() {
    set("");
    confirm(undefined);
    mode(false);
  }
  async function submit() {
    wait(true);
    try {
      if (!auth) {
        await api("login", { Password: password });
        login(true);
      } else if (Array.isArray(dialog)) {
        for (const a of dialog)
          await api("add", {
            Path: path,
            Name: a.Name,
            Password: password,
            Here: here,
          });
        select([]);
        show(2);
      } else if (dialog)
        await api("control", {
          Name: "retry",
          ID: dialog.ID,
          Password: password,
        });
      close();
      warn("");
      await refresh();
    } catch (e) {
      report(e as Error);
    } finally {
      wait(false);
    }
  }
  if (auth === undefined)
    return <div className="p-10">{error || "Connecting…"}</div>;
  if (!auth)
    return (
      <main className="grid place-items-center min-h-screen">
        <form
          className="panel w-96 max-w-full space-y-6"
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          {brand}
          <h2>Sign in to your server</h2>
          <Password label="Admin password" value={password} set={set} />
          <p>{error}</p>
          <button className="primary w-full" disabled={busy}>
            Sign in
          </button>
        </form>
      </main>
    );
  const queue = jobs.filter(
      (j) => !j.End || j.State === "Waiting for password",
    ),
    history = jobs.filter((j) => !queue.includes(j)),
    active = queue.filter((j) => j.Start && !j.End),
    completed = history.filter((j) => j.State === "Completed");
  const visible = entries
    .filter(
      (a) =>
        a.Name.toLowerCase().includes(search.toLowerCase()) &&
        (!only || a.Format || a.Dir),
    )
    .sort(
      (a, b) =>
        Number(b.Dir) - Number(a.Dir) ||
        (sort === "Name"
          ? a.Name.localeCompare(b.Name)
          : sort === "Size"
            ? b.Size - a.Size
            : b.Modified - a.Modified),
    );
  const matching = visible.filter((a) => a.Format && !a.Missing);
  function toggle(a: Item) {
    select(
      selected.includes(a) ? selected.filter((b) => b !== a) : [...selected, a],
    );
  }
  function cards(items: Job[]) {
    return items.length ? (
      items.map((j) => {
        const elapsed = Math.max(0, ((j.End || Date.now()) - j.Start) / 1000),
          rate = elapsed ? j.Done / elapsed : 0;
        return (
          <article key={j.ID}>
            <div className="flex gap-3 items-center flex-wrap">
              <FileArchive className="accent" />
              <div className="flex-1 min-w-32">
                <b>{j.Name}</b>
                <p>{j.Dest}</p>
              </div>
              <span className={j.State === "Failed" ? "bad" : "badge"}>
                {j.State}
              </span>
              {queue.includes(j) && j.State !== "Publishing" && (
                <button
                  onClick={() =>
                    api("control", { ID: j.ID, Name: "cancel" })
                      .then(refresh)
                      .catch(report)
                  }
                >
                  Cancel
                </button>
              )}
              {j.End > 0 && j.State !== "Completed" && (
                <button onClick={() => confirm(j)}>
                  {queue.includes(j) ? "Enter password" : "Retry"}
                </button>
              )}
            </div>
            {j.Message && <p>{j.Message}</p>}
            {active.includes(j) && (
              <>
                <progress
                  max={j.Total || 1}
                  value={j.Total ? j.Done : undefined}
                />
                <p>{j.File}</p>
              </>
            )}
            {j.Start > 0 && (
              <small>
                {new Date(j.Start).toLocaleString()} · {bytes(j.Done)}{" "}
                {j.Total > 0 &&
                  " / " +
                    bytes(j.Total) +
                    " · " +
                    Math.floor((100 * j.Done) / j.Total) +
                    "%"}{" "}
                · {duration(elapsed)}{" "}
                {active.includes(j) &&
                  rate > 0 &&
                  " · " +
                    bytes(rate) +
                    "/s" +
                    (j.Total
                      ? " · " + duration((j.Total - j.Done) / rate) + " left"
                      : "")}
              </small>
            )}
          </article>
        );
      })
    ) : (
      <div className="empty">
        <Layers />
        No jobs to display
      </div>
    );
  }
  return (
    <>
      <aside className={menu ? "open" : ""}>
        {brand}
        <small>WORKSPACE</small>
        {pages.map((p, i) => {
          const Icon = icons[i];
          return (
            <button
              key={p}
              className={page === i ? "current" : ""}
              onClick={() => show(i)}
            >
              <Icon />
              {p}
              {i === 2 && <span className="ml-auto">{queue.length}</span>}
            </button>
          );
        })}
        <div className="mt-auto">
          <p className="mb-4">Extractarr · v0.1.0</p>
          <button
            onClick={() =>
              api("logout")
                .then(() => location.reload())
                .catch(report)
            }
          >
            <LogOut />
            Sign out
          </button>
        </div>
      </aside>
      <main className="workspace">
        <header>
          <button
            className="md:hidden!"
            aria-label="Menu"
            onClick={() => open(!menu)}
          >
            <Menu />
          </button>
          <h1>{pages[page]}</h1>
          {page !== 1 && (
            <button className="primary ml-auto" onClick={() => show(1)}>
              <FolderOpen />
              Browse files
            </button>
          )}
        </header>
        {error && (
          <p role="alert" className="bad">
            {error}
          </p>
        )}
        {page === 0 && (
          <>
            <section className="grid grid-cols-2 lg:grid-cols-4 gap-4">
              {["Active", "Queued", "Completed", "Failed"].map((label, i) => {
                const Icon = [Activity, ListOrdered, CheckCircle2, AlertCircle][
                  i
                ];
                return (
                  <div key={label} className="panel">
                    <div className="flex items-center gap-2">
                      <Icon className={i === 3 ? "bad" : "accent"} />
                      {label}
                    </div>
                    <h1>
                      {
                        [
                          active.length,
                          queue.filter((j) => !j.Start).length,
                          completed.length,
                          history.filter((j) => j.State === "Failed").length,
                        ][i]
                      }
                    </h1>
                  </div>
                );
              })}
            </section>
            <section className="panel">
              <h2>
                Live queue
                <button onClick={() => show(2)}>
                  View all <ArrowUpRight />
                </button>
              </h2>
              {cards(
                [...active, ...queue.filter((j) => !active.includes(j))].slice(
                  0,
                  4,
                ),
              )}
            </section>
            <section className="panel">
              <h2>
                Recent history{" "}
                <small>
                  {bytes(completed.reduce((v, j) => v + j.Done, 0))} extracted
                </small>
              </h2>
              {cards(history.slice(0, 5))}
            </section>
          </>
        )}
        {page >= 2 && (
          <section className="panel">
            {cards(page === 2 ? queue : history)}
          </section>
        )}
        {page === 1 && (
          <section className="panel">
            <div className="flex items-center gap-2 flex-wrap">
              <button
                aria-label="Parent"
                disabled={!path}
                onClick={() => load(path.slice(0, path.lastIndexOf("/")))}
              >
                <ArrowLeft />
              </button>
              <button onClick={() => load("")}>
                <HardDrive />
                Mounts
              </button>
              {path
                .split("/")
                .slice(1)
                .map((n, i) => (
                  <React.Fragment key={i}>
                    <ChevronRight />
                    <button
                      onClick={() =>
                        load(
                          path
                            .split("/")
                            .slice(0, i + 2)
                            .join("/"),
                        )
                      }
                    >
                      {n}
                    </button>
                  </React.Fragment>
                ))}
              <button
                className="ml-auto"
                aria-label="Refresh"
                onClick={() => load(path)}
              >
                <RefreshCw />
              </button>
            </div>
            <div className="tools">
              <span className="field flex-1">
                <Search />
                <input
                  aria-label="Search"
                  placeholder="Search this folder"
                  value={search}
                  onChange={(e) => filter(e.target.value)}
                />
              </span>
              <select aria-label="Sort" onChange={(e) => order(e.target.value)}>
                <option>Name</option>
                <option>Size</option>
                <option>Modified</option>
              </select>
              <button onClick={() => tiles(!grid)} aria-label="Change view">
                {grid ? <List /> : <Grid2x2 />}
              </button>
              <label>
                <input
                  type="checkbox"
                  checked={only}
                  onChange={() => archives(!only)}
                />{" "}
                Archives only
              </label>
            </div>
            <div className="tools">
              <button onClick={() => select(matching)}>Select all</button>
              <button onClick={() => select([])}>Clear</button>
              <small>{free !== undefined && bytes(free) + " free"}</small>
              <button
                className="primary ml-auto"
                disabled={!selected.length}
                onClick={() => confirm(selected)}
              >
                <ArrowDownToLine />
                Extract selected ({selected.length})
              </button>
            </div>
            <div className={grid ? "tiles" : ""}>
              {visible.map((a) => (
                <div
                  className={"row " + (selected.includes(a) ? "chosen" : "")}
                  key={a.Name}
                >
                  {a.Format && (
                    <input
                      aria-label={"Select " + a.Name}
                      type="checkbox"
                      disabled={a.Missing}
                      checked={selected.includes(a)}
                      onChange={() => toggle(a)}
                    />
                  )}
                  <button
                    disabled={!a.Dir && (!a.Format || a.Missing)}
                    onClick={() =>
                      a.Dir
                        ? load(path ? path + "/" + a.Name : a.Name)
                        : confirm([a])
                    }
                  >
                    {a.Dir ? (
                      <Folder className="accent" />
                    ) : a.Format ? (
                      <FileArchive />
                    ) : (
                      <File />
                    )}
                    {a.Name}
                  </button>
                  {a.Format && (
                    <span className="badge">
                      {a.Format.toUpperCase()}{" "}
                      {a.Parts &&
                        a.Parts.length > 1 &&
                        " · " + a.Parts.length + " parts"}
                    </span>
                  )}
                  {a.Missing && <small className="bad">Missing parts</small>}
                  <small>{!a.Dir && bytes(a.Size)}</small>
                  <small>
                    {a.Modified > 0 &&
                      new Date(a.Modified * 1000).toLocaleDateString()}
                  </small>
                </div>
              ))}
            </div>
            {!visible.length && <div className="empty">No matching files</div>}
          </section>
        )}
      </main>
      <Dialog.Root open={!!dialog} onOpenChange={(v) => !v && close()}>
        <Dialog.Portal>
          <Dialog.Overlay className="overlay" />
          <Dialog.Content className="modal panel">
            <Dialog.Title>
              {Array.isArray(dialog) ? "Extract archives" : "Retry extraction"}
              <Dialog.Close aria-label="Close">
                <X />
              </Dialog.Close>
            </Dialog.Title>
            <Dialog.Description>
              Original archives are kept. Existing files stop publication.
            </Dialog.Description>
            {Array.isArray(dialog) ? (
              <>
                {dialog.map((a) => (
                  <p key={a.Name}>
                    {a.Name} · {a.Parts?.length} volume(s) · {bytes(a.Size)}
                  </p>
                ))}
                <p>
                  {path} · {bytes(free || 0)} free
                </p>
                <select
                  aria-label="Destination"
                  onChange={(e) => mode(e.target.value === "here")}
                >
                  <option value="folder">Create archive-name subfolder</option>
                  <option value="here">Extract here</option>
                </select>
              </>
            ) : (
              dialog?.Name
            )}
            <Password
              value={password}
              set={set}
              label="Archive password (optional)"
            />
            {error && <p>{error}</p>}
            <button className="primary w-full" disabled={busy} onClick={submit}>
              <LockKeyhole />
              Add to queue
            </button>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
