import { http, type Envelope } from "@/utils/requests";

/** 登录用户。后端已保证不含密码哈希。 */
export interface AuthUser {
  /** 用户 ID。 */
  id: number;
  /** 登录名。 */
  username: string;
  /** 昵称，可能为空。 */
  nickname: string;
  /** 邮箱。 */
  email: string;
  /** 状态：1 正常，0 停用，2 待审核。 */
  status: number;
  /** 角色：super_admin / admin / user。 */
  role: string;
  /** 创建时间。 */
  created_at?: string;
  /** 最后登录时间；从未登录过时后端不返回。 */
  last_login_at?: string;
  /** 密码上次修改时间。 */
  password_changed_at?: string;
  /** 是否必须先修改临时密码。 */
  must_change_password: boolean;
}

/** 注册策略。 */
export type RegistrationMode = "closed" | "open" | "review";

/** 注册策略与是否处于首次部署。 */
export interface RegistrationPolicy {
  /** 当前策略。 */
  mode: RegistrationMode;
  /** 是否为空库首次部署。 */
  bootstrap: boolean;
}

/** 注册 / 登录成功后返回的会话。 */
export interface AuthSession {
  /** 访问令牌，放进 Authorization: Bearer。 */
  token: string;
  /** 过期时间，前端可据此提前续期。 */
  expires_at: string;
  /** 当前用户。 */
  user: AuthUser;
}

/** 注册结果；review 模式下 pending 为 true 且没有令牌。 */
export interface RegisterOutcome {
  /** 访问令牌；待审核时为空。 */
  token: string;
  /** 过期时间；待审核时为空。 */
  expires_at: string;
  /** 当前用户。 */
  user: AuthUser;
  /** 是否等待管理员审核。 */
  pending: boolean;
}

/**
 * 把后端的用户对象转成前端结构。
 *
 * 字段缺失给安全兜底，不让一个字段缺失把整页打崩。
 *
 * @param raw 请求层拿到的响应体
 * @returns 前端用户结构
 */
export function mapAuthUser(raw: unknown): AuthUser {
  const envelope = raw as Envelope<AuthUser> | null | undefined;
  const data = envelope?.data;
  return {
    id: data?.id ?? 0,
    username: data?.username ?? "unknown",
    nickname: data?.nickname ?? "",
    email: data?.email ?? "",
    status: data?.status ?? 0,
    role: data?.role ?? "user",
    must_change_password: data?.must_change_password ?? false,
    ...(data?.created_at ? { created_at: data.created_at } : {}),
    ...(data?.last_login_at ? { last_login_at: data.last_login_at } : {}),
    ...(data?.password_changed_at ? { password_changed_at: data.password_changed_at } : {}),
  };
}

/**
 * 把登录结果转成前端结构。
 *
 * @param raw 请求层拿到的响应体
 * @returns 会话；缺失时 token 为空串，调用方据此判失败
 */
export function mapAuthSession(raw: unknown): AuthSession {
  const envelope = raw as Envelope<AuthSession> | null | undefined;
  const data = envelope?.data;
  return {
    token: data?.token ?? "",
    expires_at: data?.expires_at ?? "",
    user: mapAuthUser({ data: data?.user }),
  };
}

/**
 * 把注册结果转成前端结构。
 *
 * @param raw 请求层拿到的响应体
 * @returns 注册结果
 */
export function mapRegisterOutcome(raw: unknown): RegisterOutcome {
  const envelope = raw as Envelope<RegisterOutcome> | null | undefined;
  const data = envelope?.data;
  return {
    token: data?.token ?? "",
    expires_at: data?.expires_at ?? "",
    user: mapAuthUser({ data: data?.user }),
    pending: data?.pending ?? false,
  };
}

/**
 * 把注册策略转成前端结构。
 *
 * @param raw 请求层拿到的响应体
 * @returns 注册策略
 */
export function mapRegistrationPolicy(raw: unknown): RegistrationPolicy {
  const envelope = raw as Envelope<RegistrationPolicy> | null | undefined;
  const data = envelope?.data;
  const mode = data?.mode === "open" || data?.mode === "review" ? data.mode : "closed";
  return { mode, bootstrap: data?.bootstrap ?? false };
}

/**
 * 注册。
 *
 * 注册成功即返回令牌，不需要再调一次登录；review 模式下返回 pending。
 *
 * @param username 登录名
 * @param email 邮箱
 * @param password 明文密码，只在传输中出现
 * @param nickname 昵称，可为空
 * @returns 注册结果
 */
export async function register(
  username: string,
  email: string,
  password: string,
  nickname: string,
): Promise<RegisterOutcome> {
  const response = await http.post<Envelope<RegisterOutcome>>("/auth/register", {
    username,
    email,
    password,
    nickname,
  });
  return mapRegisterOutcome(response.data);
}

/**
 * 登录。
 *
 * @param username 登录名，不区分大小写
 * @param password 明文密码
 * @returns 会话
 */
export async function login(username: string, password: string): Promise<AuthSession> {
  const response = await http.post<Envelope<AuthSession>>("/auth/login", { username, password });
  return mapAuthSession(response.data);
}

/**
 * 读取公开的注册策略。
 *
 * @returns 注册策略与是否首次部署
 */
export async function fetchRegistrationPolicy(): Promise<RegistrationPolicy> {
  const response = await http.get<Envelope<RegistrationPolicy>>("/auth/registration-policy");
  return mapRegistrationPolicy(response.data);
}

/**
 * 取当前登录用户。
 *
 * 需要令牌，由请求层自动带上；失效时请求层会清令牌并通知应用回到登录页。
 *
 * @returns 用户
 */
export async function fetchProfile(): Promise<AuthUser> {
  const response = await http.get<Envelope<AuthUser>>("/auth/profile");
  return mapAuthUser(response.data);
}

/**
 * 修改当前用户昵称与邮箱。
 *
 * @param nickname 新昵称，最长 32 个字符
 * @param email 新邮箱，必填
 * @returns 更新后的用户
 */
export async function updateProfile(nickname: string, email: string): Promise<AuthUser> {
  const response = await http.patch<Envelope<AuthUser>>("/auth/profile", { nickname, email });
  return mapAuthUser(response.data);
}

/**
 * 修改当前用户密码；成功后旧令牌立即失效，必须用返回的新令牌替换本地令牌。
 *
 * @param oldPassword 原密码
 * @param newPassword 新密码
 * @returns 使用新令牌版本签发的会话
 */
export async function changePassword(
  oldPassword: string,
  newPassword: string,
): Promise<AuthSession> {
  const response = await http.post<Envelope<AuthSession>>("/auth/password", {
    old_password: oldPassword,
    new_password: newPassword,
  });
  return mapAuthSession(response.data);
}

/**
 * 吊销当前用户的全部令牌（退出所有设备）。
 */
export async function logoutAll(): Promise<void> {
  await http.post("/auth/logout-all");
}
