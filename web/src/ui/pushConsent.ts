// The first pull request from a repository to an origin URL needs a
// person's yes, since pushing publishes the branch (decision 0025). The yes
// is kept in this browser per repository and URL: a changed origin asks
// again. The runtime checks the URL itself through the request's `remote`.

const key = "redpact.pushConsent";

function consented(): string[] {
  try {
    const raw = localStorage.getItem(key);
    const list: unknown = raw ? JSON.parse(raw) : [];
    return Array.isArray(list) ? list.filter((v): v is string => typeof v === "string") : [];
  } catch {
    return [];
  }
}

export function pushConsented(repo: string, remote: string): boolean {
  return consented().includes(`${repo}\n${remote}`);
}

export function consentToPush(repo: string, remote: string): void {
  try {
    localStorage.setItem(key, JSON.stringify([...consented(), `${repo}\n${remote}`]));
  } catch {
    // Storage refused: the next pull request asks again, which is safe.
  }
}

// pushConsents lists the yeses this browser keeps, for Settings.
export function pushConsents(): { repo: string; remote: string }[] {
  return consented().map((v) => {
    const [repo, remote] = v.split("\n");
    return { repo, remote: remote ?? "" };
  });
}

// forgetPush drops one yes, so the next pull request there asks again.
export function forgetPush(repo: string, remote: string): void {
  try {
    localStorage.setItem(key, JSON.stringify(consented().filter((v) => v !== `${repo}\n${remote}`)));
  } catch {
    // Storage refused: nothing was kept to forget.
  }
}
