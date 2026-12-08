import { describe, expect, it } from "bun:test";

import { mapAuthSession, mapAuthUser } from "@/api/auth";

describe("mapAuthUser", () => {
  it("正常响应时取 data 里的字段", () => {
    const user = mapAuthUser({
      code: 0,
      msg: "ok",
      data: {
        id: 7,
        username: "alice",
        nickname: "小爱",
        status: 1,
        last_login_at: "2026-12-08T15:00:00+08:00",
      },
    });

    expect(user.id).toBe(7);
    expect(user.username).toBe("alice");
    expect(user.nickname).toBe("小爱");
    expect(user.last_login_at).toBe("2026-12-08T15:00:00+08:00");
  });

  it("字段缺失时给兜底，不把页面打崩", () => {
    const user = mapAuthUser({ code: 0, data: {} });

    expect(user.id).toBe(0);
    expect(user.username).toBe("unknown");
    expect(user.nickname).toBe("");
    expect(user.last_login_at).toBeUndefined();
  });

  it("非对象输入同样兜底", () => {
    expect(() => mapAuthUser(null)).not.toThrow();
    expect(mapAuthUser("unexpected").username).toBe("unknown");
  });
});

describe("mapAuthSession", () => {
  it("正常响应时带上令牌与用户", () => {
    const session = mapAuthSession({
      code: 0,
      data: {
        token: "a.b.c",
        expires_at: "2026-12-09T15:00:00+08:00",
        user: { id: 7, username: "alice", nickname: "", status: 1 },
      },
    });

    expect(session.token).toBe("a.b.c");
    expect(session.expires_at).toBe("2026-12-09T15:00:00+08:00");
    expect(session.user.username).toBe("alice");
  });

  it("令牌缺失时返回空串，调用方据此判失败而不是拿到 undefined", () => {
    const session = mapAuthSession({ code: 0, data: {} });

    expect(session.token).toBe("");
    expect(session.expires_at).toBe("");
    expect(session.user.id).toBe(0);
  });
});
