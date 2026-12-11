import { mapAuthUser, type AuthUser, type RegistrationMode } from "@/api/auth";
import { http, type Envelope } from "@/utils/requests";

/** 管理端用户；在登录用户字段之外多了创建时间。 */
export interface AdminUser extends AuthUser {
  /** 创建时间。 */
  created_at?: string;
}

/** 用户列表分页结果。 */
export interface AdminUserPage {
  /** 当前页用户。 */
  items: AdminUser[];
  /** 总条数。 */
  total: number;
  /** 当前页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
}

/** 各状态用户数。 */
export interface UserStats {
  /** 全部用户数。 */
  total: number;
  /** 正常用户数。 */
  active: number;
  /** 已停用用户数。 */
  disabled: number;
  /** 待审核用户数。 */
  pending: number;
}

/** 用户列表筛选条件。 */
export interface AdminUserQuery {
  /** 页码，从 1 开始。 */
  page: number;
  /** 每页条数。 */
  size: number;
  /** 用户名、昵称或邮箱模糊搜索。 */
  q: string;
  /** 角色筛选，空表示全部。 */
  role: string;
  /** 状态筛选，空表示全部；2 表示待审核。 */
  status: string;
}

/** 管理员建号输入。 */
export interface CreateUserInput {
  /** 登录名。 */
  username: string;
  /** 昵称。 */
  nickname: string;
  /** 邮箱。 */
  email: string;
  /** 角色：user / admin。 */
  role: string;
}

/** 建号结果；临时密码只返回一次。 */
export interface CreateUserResult {
  /** 新用户。 */
  user: AdminUser;
  /** 一次性临时密码。 */
  temporaryPassword: string;
}

/** 一条用户操作记录。 */
export interface UserAuditEntry {
  /** 记录 ID。 */
  id: number;
  /** 操作者 ID。 */
  actor_id: number;
  /** 操作者名称。 */
  actor_name: string;
  /** 操作者角色快照。 */
  actor_role: string;
  /** 审计模块。 */
  module: string;
  /** 严重级。 */
  severity: "info" | "warning" | "critical";
  /** 目标类型。 */
  target_type: string;
  /** 目标 ID。 */
  target_id: number;
  /** 目标名称快照。 */
  target_name: string;
  /** 目标用户 ID（旧字段）。 */
  target_user_id: number;
  /** 目标用户名（旧字段）。 */
  target_username: string;
  /** 动作枚举。 */
  action: string;
  /** 结果。 */
  result: "success" | "failure";
  /** 失败业务码。 */
  error_code: number;
  /** 失败提示。 */
  error_msg: string;
  /** 变更摘要。 */
  detail: Record<string, unknown>;
  /** 来源 IP。 */
  ip?: string;
  /** 来源 UA。 */
  user_agent: string;
  /** 请求 ID。 */
  request_id: string;
  /** 发生时间。 */
  created_at: string;
}

/** 审计分页结果。 */
export interface UserAuditPage {
  /** 当前页记录。 */
  items: UserAuditEntry[];
  /** 总条数。 */
  total: number;
  /** 当前页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
}

/** 角色枚举。 */
export const ROLE_SUPER_ADMIN = "super_admin";
/** 角色枚举。 */
export const ROLE_ADMIN = "admin";
/** 角色枚举。 */
export const ROLE_USER = "user";

/**
 * 角色展示名。
 *
 * @param role 后端角色值
 * @returns 中文展示名
 */
export function roleLabel(role: string): string {
  switch (role) {
    case ROLE_SUPER_ADMIN:
      return "超级管理员";
    case ROLE_ADMIN:
      return "管理员";
    default:
      return "用户";
  }
}

/**
 * 状态展示名。
 *
 * @param status 后端状态值
 * @returns 中文展示名
 */
export function statusLabel(status: number): string {
  switch (status) {
    case 1:
      return "正常";
    case 2:
      return "待审核";
    default:
      return "已停用";
  }
}

/**
 * 把后端用户转成管理端结构。
 *
 * @param raw 后端原始用户
 * @returns 管理端用户
 */
export function mapAdminUser(raw: unknown): AdminUser {
  const base = mapAuthUser({ data: raw });
  const createdAt = (raw as { created_at?: string } | null | undefined)?.created_at;
  return {
    ...base,
    ...(createdAt ? { created_at: createdAt } : {}),
  };
}

/**
 * 把后端审计记录转成前端结构。
 *
 * @param raw 后端原始记录
 * @returns 审计记录
 */
export function mapAuditEntry(raw: unknown): UserAuditEntry {
  const source = raw as Partial<UserAuditEntry> | null | undefined;
  return {
    id: source?.id ?? 0,
    actor_id: source?.actor_id ?? 0,
    actor_name: source?.actor_name ?? "",
    actor_role: source?.actor_role ?? "",
    module: source?.module ?? "",
    severity:
      source?.severity === "warning" || source?.severity === "critical" ? source.severity : "info",
    target_type: source?.target_type ?? "user",
    target_id: source?.target_id ?? source?.target_user_id ?? 0,
    target_name: source?.target_name ?? source?.target_username ?? "",
    target_user_id: source?.target_user_id ?? 0,
    target_username: source?.target_username ?? "",
    action: source?.action ?? "",
    result: source?.result === "failure" ? "failure" : "success",
    error_code: source?.error_code ?? 0,
    error_msg: source?.error_msg ?? "",
    detail: source?.detail ?? {},
    ...(source?.ip ? { ip: source.ip } : {}),
    user_agent: source?.user_agent ?? "",
    request_id: source?.request_id ?? "",
    created_at: source?.created_at ?? "",
  };
}

/**
 * 分页查询用户。
 *
 * @param query 筛选与分页条件
 * @returns 当前页与总数
 */
export async function listUsers(query: AdminUserQuery): Promise<AdminUserPage> {
  const response = await http.get<
    Envelope<{ items: unknown[]; total: number; page: number; size: number }>
  >("/admin/users", {
    params: {
      page: query.page,
      size: query.size,
      q: query.q || undefined,
      role: query.role || undefined,
      status: query.status || undefined,
    },
  });
  const data = response.data.data;
  return {
    items: (data?.items ?? []).map(mapAdminUser),
    total: data?.total ?? 0,
    page: data?.page ?? query.page,
    size: data?.size ?? query.size,
  };
}

/**
 * 读取各状态用户数。
 *
 * @returns 状态计数
 */
export async function getUserStats(): Promise<UserStats> {
  const response = await http.get<Envelope<UserStats>>("/admin/users/stats");
  const data = response.data.data;
  return {
    total: data?.total ?? 0,
    active: data?.active ?? 0,
    disabled: data?.disabled ?? 0,
    pending: data?.pending ?? 0,
  };
}

/**
 * 拉取单个用户。
 *
 * @param id 用户 ID
 * @returns 用户
 */
export async function getUser(id: number): Promise<AdminUser> {
  const response = await http.get<Envelope<unknown>>(`/admin/users/${id}`);
  return mapAdminUser(response.data.data);
}

/**
 * 管理员创建用户。
 *
 * @param input 建号表单
 * @returns 用户与一次性临时密码
 */
export async function createUser(input: CreateUserInput): Promise<CreateUserResult> {
  const response = await http.post<Envelope<{ user: unknown; temporary_password: string }>>(
    "/admin/users",
    input,
  );
  return {
    user: mapAdminUser(response.data.data?.user),
    temporaryPassword: response.data.data?.temporary_password ?? "",
  };
}

/**
 * 通过待审核账号。
 *
 * @param id 用户 ID
 * @returns 更新后的用户
 */
export async function approveUser(id: number): Promise<AdminUser> {
  const response = await http.post<Envelope<unknown>>(`/admin/users/${id}/approve`);
  return mapAdminUser(response.data.data);
}

/**
 * 拒绝待审核账号。
 *
 * @param id 用户 ID
 * @returns 更新后的用户
 */
export async function rejectUser(id: number): Promise<AdminUser> {
  const response = await http.post<Envelope<unknown>>(`/admin/users/${id}/reject`);
  return mapAdminUser(response.data.data);
}

/**
 * 修改用户角色。
 *
 * @param id 用户 ID
 * @param role 目标角色
 * @returns 更新后的用户
 */
export async function updateUserRole(id: number, role: string): Promise<AdminUser> {
  const response = await http.patch<Envelope<unknown>>(`/admin/users/${id}/role`, { role });
  return mapAdminUser(response.data.data);
}

/**
 * 停用或启用用户。
 *
 * @param id 用户 ID
 * @param status 1 启用，0 停用
 * @returns 更新后的用户
 */
export async function updateUserStatus(id: number, status: number): Promise<AdminUser> {
  const response = await http.patch<Envelope<unknown>>(`/admin/users/${id}/status`, { status });
  return mapAdminUser(response.data.data);
}

/**
 * 管理员重置用户密码，返回一次性临时密码。
 *
 * @param id 用户 ID
 * @returns 临时密码
 */
export async function resetUserPassword(id: number): Promise<string> {
  const response = await http.post<Envelope<{ temporary_password: string }>>(
    `/admin/users/${id}/reset-password`,
  );
  return response.data.data?.temporary_password ?? "";
}

/**
 * 强制目标用户下线。
 *
 * @param id 用户 ID
 */
export async function forceUserLogout(id: number): Promise<void> {
  await http.post(`/admin/users/${id}/logout`);
}

/**
 * 分页查询某个用户的操作记录。
 *
 * @param id 用户 ID
 * @param page 页码
 * @param size 每页条数
 * @returns 审计分页
 */
export async function listUserAudit(id: number, page = 1, size = 20): Promise<UserAuditPage> {
  const response = await http.get<
    Envelope<{ items: unknown[]; total: number; page: number; size: number }>
  >(`/admin/users/${id}/audit`, { params: { page, size } });
  const data = response.data.data;
  return {
    items: (data?.items ?? []).map(mapAuditEntry),
    total: data?.total ?? 0,
    page: data?.page ?? page,
    size: data?.size ?? size,
  };
}

/**
 * 读取注册策略。
 *
 * @returns 当前策略
 */
export async function getRegistrationSetting(): Promise<RegistrationMode> {
  const response = await http.get<Envelope<{ mode: RegistrationMode }>>(
    "/admin/settings/registration",
  );
  const mode = response.data.data?.mode;
  return mode === "open" || mode === "review" ? mode : "closed";
}

/**
 * 修改注册策略（仅超级管理员）。
 *
 * @param mode 目标策略
 */
export async function updateRegistrationSetting(mode: RegistrationMode): Promise<void> {
  await http.put("/admin/settings/registration", { mode });
}
