{
  lib,
  buildGoModule,
  makeWrapper,
  git,
  openssh,
  tig,
  serie,
}:

buildGoModule {
  pname = "gitolite-tui";
  version = "0.1.0";

  src = lib.fileset.toSource {
    root = ./.;
    fileset = lib.fileset.unions [
      ./go.mod
      ./go.sum
      ./internal
      ./main.go
      ./LICENSE
    ];
  };

  vendorHash = "sha256-uwBJAqN4sIepiiJf9lCDumLqfKJEowQO2tOiSWD3Fig=";

  nativeBuildInputs = [ makeWrapper ];
  nativeCheckInputs = [ git ];

  postFixup = ''
    wrapProgram "$out/bin/gitolite-tui" \
      --prefix PATH : "${lib.makeBinPath [ git openssh tig serie ]}"
  '';

  meta = {
    description = "Browse Gitolite repositories from the terminal";
    license = lib.licenses.mit;
    mainProgram = "gitolite-tui";
    platforms = [ "x86_64-linux" "aarch64-linux" ];
  };
}
