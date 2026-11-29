import { Suspense } from "react";
import RulesGate from "@/components/ForumRules";
import { PageLoading } from "@/components/Loading";
import ThreadPage from "./ThreadPage";

export default function Page({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<PageLoading />}>
      <RulesGate>
        <ThreadPage params={params} />
      </RulesGate>
    </Suspense>
  );
}
