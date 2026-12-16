{ self }:
{
  config,
  lib,
  pkgs,
  utils,
  ...
}:

let
  cfg = config.services.newswatcher;
  stateDir = "/var/lib/newswatcher";
  dbPath = "${stateDir}/newswatcher.db";

  commonHardening = {
    NoNewPrivileges = true;
    PrivateDevices = true;
    PrivateTmp = true;
    ProtectSystem = "strict";
    ProtectHome = true;
    ProtectKernelTunables = true;
    ProtectKernelModules = true;
    ProtectControlGroups = true;
    LockPersonality = true;
    RestrictSUIDSGID = true;
    CapabilityBoundingSet = "";
    StateDirectory = "newswatcher";
    StateDirectoryMode = "0750";
    UMask = "0027";
    RestrictAddressFamilies = [
      "AF_INET"
      "AF_INET6"
      "AF_UNIX"
    ];
  };
in
{
  options.services.newswatcher = {
    enable = lib.mkEnableOption "Newswatcher personal tech news briefing service";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "inputs.newswatcher.packages.\${pkgs.stdenv.hostPlatform.system}.default";
      description = "Newswatcher package providing the embedded web server and pipeline CLI.";
    };

    user = lib.mkOption {
      type = lib.types.str;
      default = "newswatcher";
      description = "System user under which Newswatcher services run.";
    };

    group = lib.mkOption {
      type = lib.types.str;
      default = "newswatcher";
      description = "System group under which Newswatcher services run.";
    };

    listenAddress = lib.mkOption {
      type = lib.types.str;
      default = "127.0.0.1:8088";
      description = "Listen address and port for the Newswatcher web server.";
    };

    configFile = lib.mkOption {
      type = lib.types.path;
      default = "${cfg.package}/share/newswatcher/config.jsonc";
      defaultText = lib.literalExpression ''"''${config.services.newswatcher.package}/share/newswatcher/config.jsonc"'';
      description = "Path to the Newswatcher JSONC configuration file.";
    };

    profileFile = lib.mkOption {
      type = lib.types.path;
      default = "${cfg.package}/share/newswatcher/profile.md";
      defaultText = lib.literalExpression ''"''${config.services.newswatcher.package}/share/newswatcher/profile.md"'';
      description = "Path to the Markdown editorial profile used by the briefing pipeline.";
    };

    geminiApiKeyFile = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/run/secrets/newswatcher/gemini-api-key";
      description = ''
        Absolute runtime path to a file containing the Gemini API key, loaded
        exclusively into the oneshot pipeline service via systemd LoadCredential.
        Must be a runtime string path (not a Nix path literal in the Nix store).
      '';
    };

    schedule = lib.mkOption {
      type = lib.types.str;
      default = "*-*-* 07:00:00 Europe/Paris";
      description = "systemd OnCalendar schedule for daily briefing generation.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = cfg.geminiApiKeyFile != null && cfg.geminiApiKeyFile != "";
        message = "services.newswatcher.geminiApiKeyFile must be set to a non-empty runtime file path when services.newswatcher.enable is true.";
      }
      {
        assertion =
          cfg.geminiApiKeyFile == null
          || cfg.geminiApiKeyFile == ""
          || lib.hasPrefix "/" cfg.geminiApiKeyFile;
        message = "services.newswatcher.geminiApiKeyFile must be an absolute path.";
      }
      {
        assertion =
          cfg.geminiApiKeyFile == null
          || cfg.geminiApiKeyFile == ""
          || !(
            cfg.geminiApiKeyFile == builtins.storeDir
            || lib.hasPrefix "${builtins.storeDir}/" cfg.geminiApiKeyFile
          );
        message = "services.newswatcher.geminiApiKeyFile must not point into ${builtins.storeDir} (secrets must not be stored in the world-readable Nix store).";
      }
    ];

    users.groups = lib.mkIf (cfg.group == "newswatcher") {
      newswatcher = { };
    };

    users.users = lib.mkIf (cfg.user == "newswatcher") {
      newswatcher = {
        isSystemUser = true;
        group = cfg.group;
        home = stateDir;
        description = "Newswatcher service user";
      };
    };

    # Web server has no LoadCredential and never accesses the Gemini API key.
    systemd.services.newswatcher = {
      description = "Newswatcher web UI and HTTP API";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      serviceConfig = commonHardening // {
        Type = "simple";
        User = cfg.user;
        Group = cfg.group;
        ExecStart = utils.escapeSystemdExecArgs [
          (lib.getExe cfg.package)
          "serve"
          "--config"
          (toString cfg.configFile)
          "--db"
          dbPath
          "--listen"
          cfg.listenAddress
        ];
        Restart = "on-failure";
        RestartSec = "5s";
      };
    };

    systemd.services.newswatcher-run = {
      description = "Newswatcher daily briefing generation";
      after = [ "network-online.target" ];
      wants = [ "network-online.target" ];
      serviceConfig = commonHardening // {
        Type = "oneshot";
        User = cfg.user;
        Group = cfg.group;
        ExecStart = utils.escapeSystemdExecArgs [
          (lib.getExe cfg.package)
          "run"
          "--config"
          (toString cfg.configFile)
          "--profile"
          (toString cfg.profileFile)
          "--db"
          dbPath
        ];
        LoadCredential = lib.optional (
          cfg.geminiApiKeyFile != null && cfg.geminiApiKeyFile != ""
        ) "gemini-api-key:${cfg.geminiApiKeyFile}";
        TimeoutStartSec = "10min";
      };
    };

    systemd.timers.newswatcher-run = {
      description = "Schedule Newswatcher daily briefing generation";
      wantedBy = [ "timers.target" ];
      timerConfig = {
        OnCalendar = cfg.schedule;
        Persistent = true;
        RandomizedDelaySec = "5min";
      };
    };
  };
}
