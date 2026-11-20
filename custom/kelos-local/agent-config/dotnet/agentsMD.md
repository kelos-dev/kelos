## .NET pod environment
- The .NET SDK is installed at startup into /tmp/dotnet by the Workspace setup command (it matches the repo's global.json
  when one exists). DOTNET_ROOT and DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1 are already set (the image has no ICU).
- Every Bash call is a fresh shell: run `export PATH=/tmp/dotnet:$PATH` before `dotnet`.
- If /tmp/dotnet/dotnet is missing, the install failed: say so in the PR.
- Run unit tests only (e.g. `dotnet test --filter "FullyQualifiedName!~Integration"`, adjusting to the repo's naming);
  Testcontainers/integration tests need Docker and cannot run here.
