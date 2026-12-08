import { Link } from "react-router";

import { Button } from "@/components/ui/button";

/**
 * 404 页：给一条明确的回去路径，不堆解释。
 */
export function NotFoundPage() {
  return (
    <div className="mx-auto flex w-full max-w-md flex-col items-start gap-3 py-16">
      <p className="font-mono text-3xl font-semibold tabular-nums text-muted-foreground">404</p>
      <h2 className="text-lg font-medium">这个页面不存在</h2>
      <p className="text-[0.8rem] text-muted-foreground">地址可能拼错了，或者页面还没做。</p>
      <Button size="sm" variant="outline" render={<Link to="/" />}>
        回到概览
      </Button>
    </div>
  );
}
