<script setup lang="ts">
import banner from '@/assets/about-banner.webp'
</script>

<template>
  <div class="about">
    <section class="about-hero" aria-labelledby="about-title">
      <img :src="banner" alt="" width="1800" height="1080" fetchpriority="high" />
      <div class="about-titles">
        <p>IF4020 Cryptography</p>
        <h1 id="about-title">CKKS Store</h1>
        <p>An online store that calculates with encrypted values.</p>
      </div>
      <a class="about-scroll" href="#about-details"
        >About the project <span aria-hidden="true">↓</span></a
      >
    </section>

    <article id="about-details" class="about-details">
      <h2>How the store works</h2>
      <p>
        CKKS Store is a course project that demonstrates homomorphic encryption in an online shop.
        Your local client encrypts the amount you add to your wallet and the quantity you buy. The
        store uses your public and evaluation keys to calculate the bill and update your balance
        without decrypting either value. Your client uses its secret key to read the result and
        displays it alongside an excerpt of the ciphertext.
      </p>
      <p>
        The store can see your account ID, which product and discount you selected, and when
        requests arrived. CKKS produces approximate values and protects the confidentiality of
        encrypted data. It does not authenticate a balance or prove that the server computed the
        correct result.
      </p>
      <RouterLink class="text-link" to="/shop"
        >Browse the shop <span aria-hidden="true">↗</span></RouterLink
      >
    </article>
  </div>
</template>
