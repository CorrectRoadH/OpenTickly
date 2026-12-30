import type { Route } from "./+types/docs";
import { DocsLayout } from "fumadocs-ui/layouts/docs";
import {
  DocsBody,
  DocsDescription,
  DocsPage,
  DocsTitle,
  MarkdownCopyButton,
  ViewOptionsPopover,
} from "fumadocs-ui/layouts/docs/page";
import { docsClient, source } from "@/lib/source";
import { loadDocument } from "@/lib/client-runtime";
import { i18n, resolveLocale } from "@/lib/i18n";
import { use } from "react";
import { baseOptions, gitConfig } from "@/lib/layout.shared";
import { useFumadocsLoader } from "fumadocs-core/source/client";
import { useMDXComponents } from "@/components/mdx";
import Seo from "@/components/seo";
import {
  buildBreadcrumbSchema,
  buildCanonicalUrl,
  buildDocSchema,
  resolveSiteUrl,
  siteName,
} from "@/lib/seo";

export async function loader({ params }: Route.LoaderArgs) {
  const locale = resolveLocale(params.lang);
  const slugs = params["*"].split("/").filter((v: string) => v.length > 0);
  const page = source.getPage(slugs, locale);
  if (!page) throw new Response("Not found", { status: 404 });

  return {
    title: page.data.title,
    description: page.data.description,
    slugs: page.slugs,
    path: page.path,
    url: page.url,
    locale,
    pageTree: await source.serializePageTree(source.getPageTree(locale)),
  };
}

export default function Page({ loaderData }: Route.ComponentProps) {
  const { pageTree, slugs } = useFumadocsLoader(loaderData);
  const locale = loaderData.locale;
  const prefix = locale === i18n.defaultLanguage ? "" : `/${locale}`;
  const markdownUrl = `${prefix}/llms.mdx/docs/${[...slugs, "index.mdx"].join("/")}`;

  const { path, url: pathname, title, description } = loaderData;
  const page = docsClient.getPage(path);
  if (!page) throw new Error(`Missing document: ${path}`);
  const { toc } = use(loadDocument(page));
  const Mdx = page.body;
  const siteUrl = resolveSiteUrl();
  const breadcrumbItems = [
    { name: siteName, url: buildCanonicalUrl(`${prefix}/`, siteUrl) },
    { name: "Docs", url: buildCanonicalUrl(`${prefix}/docs`, siteUrl) },
    { name: title, url: buildCanonicalUrl(pathname, siteUrl) },
  ];

  return (
    <DocsLayout {...baseOptions(locale)} tree={pageTree}>
      <DocsPage toc={toc}>
        <Seo
          locale={locale}
          pathname={pathname}
          title={title}
          description={description ?? "OpenTickly documentation"}
          type="article"
          schema={[
            buildDocSchema({
              title,
              description: description ?? "OpenTickly documentation",
              pathname,
              siteUrl,
            }),
            buildBreadcrumbSchema(breadcrumbItems),
          ]}
        />
        <DocsTitle>{title}</DocsTitle>
        <DocsDescription>{description}</DocsDescription>
        <div className="flex flex-row gap-2 items-center border-b -mt-4 pb-6">
          <MarkdownCopyButton markdownUrl={markdownUrl} />
          <ViewOptionsPopover
            markdownUrl={markdownUrl}
            githubUrl={`https://github.com/${gitConfig.user}/${gitConfig.repo}/blob/${gitConfig.branch}/content/docs/${locale}/${path}`}
          />
        </div>
        <DocsBody>
          <Mdx components={useMDXComponents()} />
        </DocsBody>
      </DocsPage>
    </DocsLayout>
  );
}
