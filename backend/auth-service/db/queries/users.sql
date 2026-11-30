-- ============================================================================
-- Domain: Auth Service / Users
-- Назначение: CRUD операции учетных записей сотрудников, поиск по логину/email,
--             проверка дубликатов, отзыв токенов и обновление профиля/паролей/аватаров.
-- Генерация Go-кода: cd backend/auth-service && sqlc generate
-- ============================================================================

-- name: CreateUser :one
-- Создает нового пользователя в системе с указанием роли и провайдера аутентификации.
INSERT INTO users (username, email, name, initials, inn, provider, role, password, avatar_url)
VALUES (
    sqlc.arg(username)::text,
    sqlc.arg(email)::text,
    sqlc.arg(name)::text,
    sqlc.arg(initials)::text,
    sqlc.arg(inn)::text,
    sqlc.arg(provider)::text,
    sqlc.arg(role)::text,
    sqlc.arg(password)::text,
    COALESCE(sqlc.narg(avatar_url)::text, '')
)
RETURNING id, token_version, username, email, name, initials, inn, provider, role, password, avatar_url;

-- name: GetUserByID :one
-- Возвращает пользователя по его первичному 64-битному идентификатору.
SELECT id, token_version, username, email, name, initials, inn, provider, role, password, avatar_url
FROM users
WHERE id = sqlc.arg(id)::bigint;

-- name: GetUserByEmail :one
-- Точный поиск пользователя исключительно по нормализованному email (используется для OAuth).
SELECT id, token_version, username, email, name, initials, inn, provider, role, password, avatar_url
FROM users
WHERE email != '' AND LOWER(TRIM(email)) = LOWER(TRIM(sqlc.arg(email)::text))
LIMIT 1;

-- name: GetUserByLoginOrEmail :one
-- Выполняет поиск пользователя для формы входа по логину, email, ФИО или инициалам
-- с нормализацией регистра и очисткой крайних пробелов (LOWER(TRIM(...))).
SELECT id, token_version, username, email, name, initials, inn, provider, role, password, avatar_url
FROM users
WHERE (username != '' AND LOWER(TRIM(username)) = LOWER(TRIM(sqlc.arg(login)::text)))
   OR (email != '' AND LOWER(TRIM(email)) = LOWER(TRIM(sqlc.arg(login)::text)))
   OR LOWER(TRIM(name)) = LOWER(TRIM(sqlc.arg(login)::text))
   OR (initials != '' AND LOWER(TRIM(initials)) = LOWER(TRIM(sqlc.arg(login)::text)))
LIMIT 1;

-- name: GetUserByEmailOrName :one
-- Ищет пользователя по совпадению email, username или имени.
SELECT id, token_version, username, email, name, initials, inn, provider, role, password, avatar_url
FROM users
WHERE (username != '' AND LOWER(TRIM(username)) = LOWER(TRIM(sqlc.arg(email)::text)))
   OR (email != '' AND LOWER(TRIM(email)) = LOWER(TRIM(sqlc.arg(email)::text)))
   OR LOWER(TRIM(name)) = LOWER(TRIM(sqlc.arg(name)::text))
   OR (initials != '' AND LOWER(TRIM(initials)) = LOWER(TRIM(sqlc.arg(email)::text)))
LIMIT 1;

-- name: UpdateUser :execrows
-- Административное обновление всех основных полей пользователя.
-- При смене роли атомарно инкрементируется token_version для отзыва старых токенов.
UPDATE users
SET
    username = COALESCE(NULLIF(sqlc.arg(username)::text, ''), username),
    name = COALESCE(NULLIF(sqlc.arg(name)::text, ''), name),
    email = COALESCE(NULLIF(sqlc.arg(email)::text, ''), email),
    initials = COALESCE(NULLIF(sqlc.arg(initials)::text, ''), initials),
    inn = COALESCE(NULLIF(sqlc.arg(inn)::text, ''), inn),
    role = COALESCE(NULLIF(sqlc.arg(role)::text, ''), role),
    avatar_url = COALESCE(sqlc.narg(avatar_url)::text, avatar_url),
    token_version = CASE
        WHEN NULLIF(sqlc.arg(role)::text, '') IS NOT NULL AND NULLIF(sqlc.arg(role)::text, '') <> role THEN token_version + 1
        ELSE token_version
    END
WHERE id = sqlc.arg(id);

-- name: UpdateUserProfile :execrows
-- Пользовательское обновление личного профиля (ФИО, username, ИНН).
UPDATE users
SET
    name = COALESCE(NULLIF(sqlc.arg(name)::text, ''), name),
    username = COALESCE(NULLIF(sqlc.arg(username)::text, ''), username),
    inn = COALESCE(NULLIF(sqlc.arg(inn)::text, ''), inn)
WHERE id = sqlc.arg(id);

-- name: UpdateUserPassword :execrows
-- Обновляет захэшированный пароль пользователя по его ID и отзывает активные токены.
UPDATE users
SET password = sqlc.arg(password)::text,
    token_version = token_version + 1
WHERE id = sqlc.arg(id);

-- name: IncrementUserTokenVersion :execrows
-- Инкрементирует token_version для отзыва всех выпущенных JWT и сессий пользователя.
UPDATE users
SET token_version = token_version + 1
WHERE id = sqlc.arg(id)::bigint;

-- name: UpdateUserAvatar :execrows
-- Обновляет URL аватара пользователя.
UPDATE users
SET avatar_url = sqlc.arg(avatar_url)::text
WHERE id = sqlc.arg(id);

-- name: DeleteUser :execrows
-- Физически удаляет пользователя по ID (для мягкого удаления см. deleted_at).
DELETE FROM users WHERE id = sqlc.arg(id)::bigint;

-- name: FindAllUsers :many
-- Возвращает список всех пользователей системы, отсортированный по ID.
SELECT id, token_version, username, email, name, initials, inn, provider, role, password, avatar_url
FROM users
ORDER BY id;

-- name: ExistsByUsername :one
-- Проверяет занятость логина (username) без учета регистра.
SELECT COUNT(*) > 0 AS exists FROM users
WHERE username != '' AND LOWER(TRIM(username)) = LOWER(TRIM(sqlc.arg(username)::text));

-- name: ExistsByEmail :one
-- Проверяет занятость email без учета регистра.
SELECT COUNT(*) > 0 AS exists FROM users
WHERE email != '' AND LOWER(TRIM(email)) = LOWER(TRIM(sqlc.arg(email)::text));

-- name: ExistsByName :one
-- Проверяет существование пользователя с точным именем (ФИО) без учета регистра.
SELECT COUNT(*) > 0 AS exists FROM users
WHERE LOWER(TRIM(name)) = LOWER(TRIM(sqlc.arg(name)::text));

-- name: CountAllUsers :one
-- Возвращает общее количество зарегистрированных пользователей.
SELECT COUNT(*)::BIGINT AS count FROM users;

-- name: CountUsersByRole :one
-- Возвращает количество пользователей с указанной ролью (используется для защиты последнего администратора).
SELECT COUNT(*)::BIGINT AS count FROM users
WHERE role = sqlc.arg(role)::text;
