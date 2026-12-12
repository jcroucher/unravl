// One binary: no arguments (or `serve`) serves; a command name runs that command.
fn main() -> std::process::ExitCode {
    app::run()
}
