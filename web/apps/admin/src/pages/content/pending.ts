import {
  postApiAdminHomePinsPublish,
  postApiAdminNewsIntroPublish,
  postApiAdminPagesIdPublish,
  type CallExtras,
  type Requester,
  type GetApiAdminArticlesIdOut,
  type GetApiAdminArticlesQuery,
  type GetApiAdminHomePinsDraftOut,
  type GetApiAdminNewsIntroOut,
  type GetApiAdminImageCollectionsOut,
  type GetApiAdminPagesOut,
  type GetApiAdminPagesIdOut,
  type PatchApiAdminImagesIdIn,
  type PatchApiAdminImagesIdOut,
  type PostApiAdminMarkdownPreviewIn,
  type PostApiAdminMarkdownPreviewOut,
} from "@sjtu-ow/api"

export {
  getApiAdminArticlesId as readArticleEditor,
  getApiAdminArticlesNew as readNewArticleEditor,
  getApiAdminArticles as listContentArticles,
  getApiAdminImageCollections as readCollectionTree,
  getApiAdminPages as readSiteParts,
  getApiAdminPagesId as readPlainPage,
  getApiAdminHomePinsDraft as readHomeDraft,
  getApiAdminNewsIntro as readNewsDraft,
  postApiAdminMarkdownPreview as createMarkdownPreview,
  patchApiAdminImagesId as saveImage,
  patchApiAdminPagesId as savePlainPage,
  patchApiAdminHomePinsDraft as saveHomeDraft,
  patchApiAdminNewsIntro as saveNewsDraft,
} from "@sjtu-ow/api"

export type ArticleCapabilities = GetApiAdminArticlesIdOut["capabilities"]
export type ArticleEditorProjection = GetApiAdminArticlesIdOut
export type ArticleFilters = GetApiAdminArticlesQuery
export type MarkdownPreviewInput = PostApiAdminMarkdownPreviewIn
export type MarkdownPreviewResult = PostApiAdminMarkdownPreviewOut
export type ImageEditValues = PatchApiAdminImagesIdOut["values"]
export type ImageEditInput = PatchApiAdminImagesIdIn
export type ImageEditReceipt = PatchApiAdminImagesIdOut
export type CollectionNode = GetApiAdminImageCollectionsOut["collections"][number]
export type PlainPageDraft = GetApiAdminPagesIdOut["draft"]
export type PlainPage = GetApiAdminPagesIdOut["page"]
export type PlainPageDetail = GetApiAdminPagesIdOut
export type HomePinsDraft = GetApiAdminHomePinsDraftOut["draft"]
export type NewsIntroDraft = GetApiAdminNewsIntroOut["draft"]
export type SitePartsProjection = GetApiAdminPagesOut
export type HomeDraftProjection = GetApiAdminHomePinsDraftOut
export type NewsDraftProjection = GetApiAdminNewsIntroOut

export function publishPlainPage(api: Requester, id: number, version: number, extras: CallExtras = {}) {
  return postApiAdminPagesIdPublish(api, id, { base_version: version }, extras)
}
export function publishHomeDraft(api: Requester, version: number, extras: CallExtras = {}) {
  return postApiAdminHomePinsPublish(api, { base_version: version }, extras)
}
export function publishNewsDraft(api: Requester, version: number, extras: CallExtras = {}) {
  return postApiAdminNewsIntroPublish(api, { base_version: version }, extras)
}
