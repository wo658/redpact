export function RepositoryPicker({
  repos,
  value,
  onChange,
}: {
  repos: { id: string; name: string }[];
  value: string;
  onChange: (id: string) => void;
}) {
  return (
    <div role="group" aria-label="Repository" className="repo-picker">
      {repos.map((repo) => (
        <button key={repo.id} type="button" aria-pressed={value === repo.id} onClick={() => onChange(repo.id)}>
          {repo.name}
        </button>
      ))}
    </div>
  );
}
