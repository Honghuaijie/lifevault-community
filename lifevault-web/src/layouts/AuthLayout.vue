<template>
  <main class="flex min-h-screen items-center justify-center bg-slate-100 px-4 py-10">
    <section class="w-full max-w-md rounded-2xl bg-white p-6 shadow-sm sm:p-8">
      <slot>
        <RouterView />
      </slot>
    </section>
  </main>
</template>
