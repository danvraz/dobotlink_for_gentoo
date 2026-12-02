// Prevents additional console window on Windows in release, DO NOT REMOVE!!
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::env;
use std::path::PathBuf;
use std::process::ExitCode;

use dobotlink_app_lib::status::{self, Snapshot};

fn main() -> ExitCode {
    ensure_runtime_dir();
    match run(env::args().skip(1).collect()) {
        Ok(code) => code,
        Err(error) => {
            eprintln!("dobotlink-app: {error}");
            ExitCode::from(1)
        }
    }
}

fn run(args: Vec<String>) -> Result<ExitCode, String> {
    let mut command = "open";
    let mut json = false;
    let mut socket = status::default_socket();
    let mut index = 0;

    if let Some(first) = args.first() {
        if first == "open"
            || first == "status"
            || first == "--help"
            || first == "-h"
            || first == "--version"
        {
            command = first.as_str();
            index = 1;
        }
    }

    while index < args.len() {
        match args[index].as_str() {
            "--json" => json = true,
            "--socket" => {
                index += 1;
                socket = PathBuf::from(args.get(index).ok_or("expected a socket path")?);
            }
            "--help" | "-h" => command = "--help",
            "--version" => command = "--version",
            other => return Err(format!("unexpected argument {other}")),
        }
        index += 1;
    }

    match command {
        "--help" | "-h" => {
            println!(
                "Usage: dobotlink-app [open|status] [--socket PATH] [--json]\n\n\
                 open     show the 3D schematic and status window\n\
                 status   print the bridge snapshot and exit 0, or exit 1 when it is down"
            );
            Ok(ExitCode::SUCCESS)
        }
        "--version" => {
            println!("dobotlink-app {}", env!("CARGO_PKG_VERSION"));
            Ok(ExitCode::SUCCESS)
        }
        "status" => print_status(&socket, json),
        "open" => {
            let _ = status::start_bridge();
            dobotlink_app_lib::run_gui(socket)?;
            Ok(ExitCode::SUCCESS)
        }
        _ => Err(format!("unknown command {command}")),
    }
}

fn print_status(socket: &std::path::Path, json: bool) -> Result<ExitCode, String> {
    let snapshot = status::fetch(socket)?;
    if json {
        println!(
            "{}",
            serde_json::to_string_pretty(&snapshot).map_err(|err| err.to_string())?
        );
    } else {
        println!("{}", human(&snapshot));
    }
    Ok(ExitCode::SUCCESS)
}

fn ensure_runtime_dir() {
    if env::var_os("XDG_RUNTIME_DIR").is_some() {
        return;
    }
    let uid = std::fs::read_to_string("/proc/self/status")
        .ok()
        .and_then(|text| {
            text.lines().find_map(|line| {
                let rest = line.strip_prefix("Uid:")?;
                rest.split_whitespace().next()?.parse::<u32>().ok()
            })
        })
        .unwrap_or(0);
    unsafe { env::set_var("XDG_RUNTIME_DIR", format!("/run/user/{uid}")) }
}

fn human(snapshot: &Snapshot) -> String {
    format!(
        "online {}  lab {}  {} device(s)",
        snapshot.version,
        snapshot.lab_version,
        snapshot.ports.len()
    )
}
