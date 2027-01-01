#!/usr/bin/env bash

set -Eeuo pipefail

if [[ -z "${ISSUES_DIR:-}" ]]; then
  if command -v git >/dev/null 2>&1; then
    cwd_root="$(git rev-parse --show-toplevel 2>/dev/null || true)"
    if [[ -n "$cwd_root" ]]; then
      script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
      script_root="$(git -C "$script_dir" rev-parse --show-toplevel 2>/dev/null || true)"
      if [[ -n "$script_root" ]]; then
        ISSUES_DIR="$script_root/issues"
      else
        ISSUES_DIR="$cwd_root/issues"
      fi
    else
      ISSUES_DIR="issues"
    fi
  else
    ISSUES_DIR="issues"
  fi
fi
tmp_dir=""
lock_held=0
restore_cache=0
publishing=0
lock_dir="$ISSUES_DIR/.sync-lock"

rollback_cache() {
  local failed=0
  local file
  if ((publishing)); then
    for file in "${new_files[@]}"; do
      rm -f -- "$ISSUES_DIR/${file##*/}" || failed=1
    done
  fi

  local backups=("$lock_dir"/*.md)
  if ((${#backups[@]} > 0)); then
    mv -- "${backups[@]}" "$ISSUES_DIR/" || failed=1
  fi
  return "$failed"
}

cleanup() {
  if ((lock_held)); then
    if ((restore_cache)) && ! rollback_cache; then
      printf 'Erro: não foi possível restaurar todo o cache. Backups restantes em %s.\n' "$lock_dir" >&2
    else
      rm -rf -- "$lock_dir"
    fi
  fi
  if [[ -n "$tmp_dir" && -d "$tmp_dir" ]]; then
    rm -rf -- "$tmp_dir"
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if ! command -v gh >/dev/null 2>&1; then
  printf 'Erro: GitHub CLI (gh) não está instalado ou não está no PATH.\n' >&2
  exit 1
fi

mkdir -p -- "$ISSUES_DIR"

printf 'Sincronizando issues abertas do GitHub...\n'

# O cache atual só é substituído depois que a consulta e o processamento de
# todas as issues terminarem com sucesso.
tmp_dir=$(mktemp -d "${ISSUES_DIR}.tmp.XXXXXX")
issue_data="$tmp_dir/issues.txt"

# Uma única consulta traz todos os dados necessários. Cada campo é codificado
# individualmente para que tabs e quebras de linha do título, corpo ou
# comentários não quebrem o registro. O separador | está fora do alfabeto
# Base64 e preserva campos vazios na leitura com IFS.
if ! gh issue list \
  --state open \
  --limit 1000 \
  --json number,title,body,labels,comments \
  --jq '.[] | [(.number | tostring), (.title // ""), (.labels | map(.name) | join(", ")), (.body // ""), (.comments | map("### Comentário por @\(.author.login):\n\(.body)\n") | join("\n"))] | map(@base64) | join("|")' \
  > "$issue_data"; then
  printf 'Erro: não foi possível consultar as issues abertas. Verifique a autenticação e a conexão.\n' >&2
  exit 1
fi

if printf '' | base64 --decode >/dev/null 2>&1; then
  base64_decode=(base64 --decode)
else
  base64_decode=(base64 -D)
fi

decode_base64() {
  printf '%s' "$1" | "${base64_decode[@]}"
}

count=0

while IFS= read -r record || [[ -n "$record" ]]; do
  # O registro é produzido pelo --jq acima, portanto deve sempre conter
  # exatamente quatro barras verticais separando os cinco campos codificados.
  record_without_separators="${record//|/}"
  separator_count=$((${#record} - ${#record_without_separators}))
  if ((separator_count != 4)); then
    printf 'Erro: resposta inválida ao consultar as issues abertas.\n' >&2
    exit 1
  fi

  IFS='|' read -r encoded_num encoded_title encoded_labels encoded_body encoded_comments <<< "$record"
  if ! num=$(decode_base64 "$encoded_num") || ! title=$(decode_base64 "$encoded_title") \
    || ! labels=$(decode_base64 "$encoded_labels") || ! body=$(decode_base64 "$encoded_body") \
    || ! comments=$(decode_base64 "$encoded_comments"); then
    printf 'Erro: resposta inválida ao consultar os dados das issues abertas.\n' >&2
    exit 1
  fi

  slug=$(printf '%s' "$title" \
    | LC_ALL=C tr '[:upper:]' '[:lower:]' \
    | tr ' ' '-' \
    | LC_ALL=C sed -e 's/[^a-z0-9-]//g' -e 's/-\+/-/g' -e 's/^-*//' -e 's/-*$//' \
    | cut -c1-40)
  slug="${slug:-issue}"
  filename="${num}-${slug}.md"

  printf ' -> Sincronizando: #%s - %s\n' "$num" "$title"

  {
    printf '# Issue #%s: %s\n' "$num" "$title"
    if [[ -n "$labels" ]]; then
      printf '**Labels**: %s\n' "$labels"
    fi
    printf '\n## Descrição\n'
    printf '%s\n' "$body"
    printf '\n'

    if [[ -n "$comments" ]]; then
      printf '## Discussão\n'
      printf '%s\n' "$comments"
    fi
  } > "$tmp_dir/$filename"

  count=$((count + 1))
done < "$issue_data"

shopt -s nullglob
if ! mkdir -- "$lock_dir"; then
  printf 'Erro: não foi possível bloquear o cache de issues em %s.\n' "$lock_dir" >&2
  exit 1
fi
lock_held=1

new_files=("$tmp_dir"/*.md)
for file in "${new_files[@]}"; do
  destination="$ISSUES_DIR/${file##*/}"
  if [[ -e "$destination" && ! -f "$destination" && ! -L "$destination" ]]; then
    printf 'Erro: destino do cache não é um arquivo: %s\n' "$destination" >&2
    exit 1
  fi
done

old_files=()
for file in "$ISSUES_DIR"/*.md; do
  if [[ -f "$file" || -L "$file" ]]; then
    old_files+=("$file")
  fi
done

# Preserve o snapshot anterior até publicar todos os novos arquivos.
restore_cache=1
if ((${#old_files[@]} > 0)) && ! mv -- "${old_files[@]}" "$lock_dir/"; then
  printf 'Erro: não foi possível guardar o cache anterior.\n' >&2
  exit 1
fi

publishing=1
if ((${#new_files[@]} > 0)) && ! mv -- "${new_files[@]}" "$ISSUES_DIR/"; then
  printf 'Erro: não foi possível publicar o novo cache.\n' >&2
  exit 1
fi
restore_cache=0

if [[ "$ISSUES_DIR" == /* ]]; then
  printf 'Sincronização concluída com sucesso! %d issues ativas salvas em %s/\n' "$count" "$ISSUES_DIR"
else
  printf 'Sincronização concluída com sucesso! %d issues ativas salvas em ./%s/\n' "$count" "$ISSUES_DIR"
fi
