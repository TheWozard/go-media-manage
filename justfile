gobin := `go env GOBIN`
bin_dir := if gobin != "" { gobin } else { `go env GOPATH` + "/bin" }
completions_dir := env("XDG_DATA_HOME", env("HOME") + "/.local/share") + "/bash-completion/completions"

# Build and install gmm, then refresh its bash completion
install:
    go install ./gmm
    mkdir -p "{{completions_dir}}"
    "{{bin_dir}}/gmm" completion bash > "{{completions_dir}}/gmm"
    @echo "Installed {{bin_dir}}/gmm and {{completions_dir}}/gmm"

# Remove gmm and its bash completion
uninstall:
    rm -f "{{bin_dir}}/gmm" "{{completions_dir}}/gmm"
