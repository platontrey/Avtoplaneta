#!/usr/bin/env python3
"""
Интерактивная утилита входа в Drom.ru через видимое окно браузера.

Открывает настоящий Chromium (headless=False) на странице https://my.drom.ru/sign.
Пользователь самостоятельно вводит логин/пароль и при необходимости проходит
reCAPTCHA или 2FA-подтверждение, после чего утилита сохраняет cookie сессии
в файл drom_session.json и (опционально) загружает их на сервер Avtoplaneta.
"""

import argparse
import getpass
import json
import os
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Dict, List, Optional

DROM_SIGN_URL = "https://my.drom.ru/sign"
DROM_COOKIE_URLS = [
    "https://my.drom.ru",
    "https://baza.drom.ru",
    "https://drom.ru",
]
AUTH_COOKIE_NAMES = {"uid", "login", "boobs"}
DEFAULT_OUT_PATH = os.path.join("backend", "messaging-service", "drom_session.json")


def collect_drom_cookies(context) -> List[Dict[str, str]]:
    """Собирает и дедуплицирует cookie доменов Drom из контекста Playwright."""
    raw_cookies = context.cookies(DROM_COOKIE_URLS)
    order: List[str] = []
    values: Dict[str, str] = {}
    for item in raw_cookies:
        domain = str(item.get("domain", "")).lower()
        if "drom.ru" not in domain:
            continue
        name = str(item.get("name", "")).strip()
        value = str(item.get("value", "")).strip()
        if not name or not value:
            continue
        if name not in values:
            order.append(name)
        values[name] = value
    return [{"name": name, "value": values[name]} for name in order]


def has_authenticated_session(cookies: List[Dict[str, str]], current_url: str) -> bool:
    """Проверяет наличие реальных cookie авторизации и уход со страницы входа/капчи."""
    parsed = urllib.parse.urlparse(current_url or "")
    path = parsed.path.lower()
    if "drom.ru" not in parsed.netloc.lower():
        return False
    if "/sign" in path or "/verify" in path:
        return False
    names = {c["name"] for c in cookies if c.get("value")}
    return bool(names & AUTH_COOKIE_NAMES)


def write_session_atomic(out_path: str, payload: Dict[str, object]) -> None:
    """Атомарно записывает JSON-сессию на диск с правами 0600."""
    target = Path(out_path)
    target.parent.mkdir(parents=True, exist_ok=True)
    serialized = json.dumps(payload, ensure_ascii=False, indent=2) + "\n"

    fd, tmp_path = tempfile.mkstemp(prefix=".drom_session.", suffix=".tmp", dir=str(target.parent))
    try:
        os.chmod(tmp_path, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            handle.write(serialized)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp_path, target)
    except Exception:
        if os.path.exists(tmp_path):
            os.remove(tmp_path)
        raise


def http_json_post(url: str, body: bytes, token: Optional[str] = None) -> Dict[str, object]:
    """Выполняет POST-запрос с JSON-телом и возвращает разобранный JSON-ответ."""
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"

    req = urllib.request.Request(url, data=body, headers=headers, method="POST")
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            raw = resp.read().decode("utf-8", errors="replace")
            return json.loads(raw) if raw.strip() else {}
    except urllib.error.HTTPError as err:
        err_body = err.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"HTTP {err.code} от {url}: {err_body}") from err
    except urllib.error.URLError as err:
        raise RuntimeError(f"Ошибка сети при запросе {url}: {err.reason}") from err


def obtain_avtoplaneta_token(api_url: str, email: str, password: str) -> str:
    """Получает JWT-токен Avtoplaneta по логину/паролю через /api/v1/auth/login."""
    if not email:
        email = input("Email в Avtoplaneta (администратор/менеджер): ").strip()
    if not password:
        password = getpass.getpass("Пароль в Avtoplaneta: ")

    login_url = f"{api_url.rstrip('/')}/api/v1/auth/login"
    payload = json.dumps({"email": email, "password": password}).encode("utf-8")
    resp = http_json_post(login_url, payload)
    token = str(resp.get("token") or resp.get("access_token") or "").strip()
    if not token:
        raise RuntimeError("Сервер Avtoplaneta не вернул JWT-токен при входе.")
    return token


def upload_session_to_server(api_url: str, token: str, session_payload: Dict[str, object]) -> None:
    """Отправляет полученную сессию Drom на бэкенд Avtoplaneta."""
    session_url = f"{api_url.rstrip('/')}/api/v1/messaging/drom/auth/session"
    body = json.dumps(session_payload).encode("utf-8")
    resp = http_json_post(session_url, body, token=token)
    if not resp.get("success"):
        raise RuntimeError(f"Сервер отклонил сессию: {resp}")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Интерактивный вход в Drom через видимое окно браузера и сохранение cookie сессии."
    )
    parser.add_argument(
        "--api-url",
        default=os.getenv("AVTOPLANETA_API_URL", "").strip(),
        help="Базовый URL сервера Avtoplaneta (например, https://avtoplaneta70.ru). Если указан — сессия отправится на сервер.",
    )
    parser.add_argument(
        "--token",
        default=os.getenv("AVTOPLANETA_TOKEN", "").strip(),
        help="JWT-токен Avtoplaneta (или env AVTOPLANETA_TOKEN). Если не задан при --api-url, будет выполнен вход по email/паролю.",
    )
    parser.add_argument(
        "--email",
        default="",
        help="Email пользователя Avtoplaneta для получения токена (если не передан --token).",
    )
    parser.add_argument(
        "--password",
        default="",
        help="Пароль пользователя Avtoplaneta (если не задан — запрашивается скрытым вводом).",
    )
    parser.add_argument(
        "--out",
        default=DEFAULT_OUT_PATH,
        help=f"Путь для сохранения JSON-файла сессии (по умолчанию: {DEFAULT_OUT_PATH}).",
    )
    parser.add_argument(
        "--timeout",
        type=int,
        default=300,
        help="Таймаут ожидания ручного входа в браузере в секундах (по умолчанию: 300).",
    )
    return parser.parse_args()


def main() -> int:
    args = parse_args()

    try:
        from playwright.sync_api import sync_playwright
    except ImportError:
        print(
            "❌ Не установлен пакет playwright.\n"
            "Установите его командами:\n"
            "  pip install playwright\n"
            "  playwright install chromium",
            file=sys.stderr,
        )
        return 1

    print("🌐 Запускаю видимое окно Chromium для входа в Drom...")
    print("👉 Войдите в аккаунт в открывшемся окне браузера (при необходимости пройдите капчу или введите SMS-код).")

    captured_cookies: List[Dict[str, str]] = []
    with sync_playwright() as p:
        browser = p.chromium.launch(headless=False)
        context = browser.new_context(locale="ru-RU")
        page = context.new_page()
        page.goto(DROM_SIGN_URL, wait_until="domcontentloaded")

        deadline = time.monotonic() + max(10, args.timeout)
        while time.monotonic() < deadline:
            if page.is_closed():
                print("❌ Окно браузера было закрыто до завершения входа.", file=sys.stderr)
                browser.close()
                return 1

            cookies = collect_drom_cookies(context)
            if has_authenticated_session(cookies, page.url):
                captured_cookies = cookies
                break

            page.wait_for_timeout(1000)

        browser.close()

    if not captured_cookies:
        print(
            f"⏱️ Истекло время ожидания входа ({args.timeout} сек). Повторите запуск утилиты.",
            file=sys.stderr,
        )
        return 1

    session_payload: Dict[str, object] = {"cookies": captured_cookies}
    write_session_atomic(args.out, session_payload)
    print(f"✅ Сессия Drom сохранена в файл: {args.out} (cookie: {len(captured_cookies)} шт.)")

    if args.api_url:
        token = args.token
        if not token:
            print("🔐 Получаем токен авторизации Avtoplaneta...")
            token = obtain_avtoplaneta_token(args.api_url, args.email, args.password)

        print(f"☁️ Отправляем сессию на сервер {args.api_url}...")
        upload_session_to_server(args.api_url, token, session_payload)
        print("✅ Сессия успешно проверена и активирована на сервере Avtoplaneta!")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
